// Package tgbot — минимальный Telegram-бот без внешних зависимостей.
// Задачи: собрать телефон (кнопка «Поделиться номером»), принимать
// Live Location водителей (фоновый трекинг через сам Telegram) и слать
// уведомления пользователям в чат.
package tgbot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"
)

type Bot struct {
	token     string
	api       string
	client    *http.Client
	log       *zap.Logger
	webappURL string

	// Колбэки в приложение.
	// OnContact — человек поделился своим номером. Непустой ответ заменяет
	// обычное "номер получен" (например, код для входа в приложение).
	OnContact func(ctx context.Context, telegramID int64, phone string) string
	// OnStart — бота открыли по ссылке с параметром (t.me/<бот>?start=…).
	// Возвращает ответ и нужно ли показать кнопку "Поделиться номером";
	// пустой ответ — обычное приветствие.
	OnStart    func(ctx context.Context, telegramID int64, payload string) (string, bool)
	OnLocation func(ctx context.Context, telegramID int64, lat, lng, accuracy float64)
	// OnUser — кто написал боту: его id и ник (ника может не быть).
	OnUser func(ctx context.Context, telegramID int64, username string)
	// OnAdmin — пускать ли этот аккаунт в панель управления (/admin). Остальным
	// бот не отвечает: о том, что панель здесь есть, посторонним знать незачем.
	OnAdmin func(ctx context.Context, telegramID int64) bool
	// OnChoice — нажали кнопку под вопросом бота. Возвращает, чем закончилось:
	// эта строка заменяет кнопки. Пусто — кнопки остаются, человек попробует ещё раз.
	OnChoice func(ctx context.Context, telegramID int64, data string) string
}

func New(token, webappURL string, log *zap.Logger) *Bot {
	// Адрес API можно подменить через TELEGRAM_API_BASE: нужно, чтобы
	// прогонять вход с ботом на тестовом стенде, не дёргая настоящий Telegram.
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("TELEGRAM_API_BASE")), "/")
	if base == "" {
		base = "https://api.telegram.org"
	}
	return &Bot{
		token:     token,
		api:       base + "/bot" + token,
		client:    &http.Client{Timeout: 35 * time.Second},
		log:       log,
		webappURL: webappURL,
	}
}

func (b *Bot) Enabled() bool { return b != nil && b.token != "" }

// ── типы Telegram Update (только нужные поля) ──

type update struct {
	UpdateID      int64    `json:"update_id"`
	Message       *message `json:"message"`
	EditedMessage *message `json:"edited_message"`
	Callback      *struct {
		ID      string   `json:"id"`
		From    *tgUser  `json:"from"`
		Message *message `json:"message"`
		Data    string   `json:"data"`
	} `json:"callback_query"`
}
type message struct {
	ID       int64     `json:"message_id"`
	From     *tgUser   `json:"from"`
	Chat     *chat     `json:"chat"`
	Text     string    `json:"text"`
	Contact  *contact  `json:"contact"`
	Location *location `json:"location"`
}
type tgUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}
type chat struct {
	ID int64 `json:"id"`
}
type contact struct {
	PhoneNumber string `json:"phone_number"`
	UserID      int64  `json:"user_id"`
}
type location struct {
	Lat        float64  `json:"latitude"`
	Lng        float64  `json:"longitude"`
	Accuracy   *float64 `json:"horizontal_accuracy"`
	LivePeriod *int     `json:"live_period"`
}

// Start запускает long polling в горутине.
func (b *Bot) Start(ctx context.Context) {
	if !b.Enabled() {
		if b != nil && b.log != nil {
			b.log.Info("telegram bot disabled: no token")
		}
		return
	}
	go func() {
		var offset int64
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			updates, err := b.getUpdates(ctx, offset)
			if err != nil {
				if b.log != nil {
					b.log.Warn("telegram getUpdates failed", zap.String("error", strings.ReplaceAll(err.Error(), b.token, "***")))
				}
				time.Sleep(3 * time.Second)
				continue
			}
			for _, u := range updates {
				offset = u.UpdateID + 1
				b.handle(ctx, u)
			}
		}
	}()
	if b.log != nil {
		b.log.Info("telegram bot started (long polling)")
	}
}

func (b *Bot) handle(ctx context.Context, u update) {
	if u.Callback != nil {
		b.handleChoice(ctx, u)
		return
	}
	msg := u.Message
	if msg == nil {
		msg = u.EditedMessage // live location приходит edited_message
	}
	if msg == nil || msg.From == nil {
		return
	}
	tgID := msg.From.ID
	// После разбора: ник пишется к контакту, а тот появляется ниже. Живую
	// геопозицию пропускаем: она приходит каждые несколько секунд.
	if b.OnUser != nil && msg.Location == nil {
		defer b.OnUser(ctx, tgID, msg.From.Username)
	}

	switch {
	case msg.Contact != nil:
		// Принимаем только СВОЙ контакт (не чужой из адресной книги).
		if msg.Contact.UserID != tgID {
			// Раньше бот молчал, и человек не понимал, почему ничего не происходит.
			_ = b.send(ctx, msg.Chat.ID, "Нужен ваш собственный номер: нажмите кнопку \"Поделиться номером\" ниже.", contactKeyboard())
			return
		}
		if b.OnContact != nil {
			if reply := b.OnContact(ctx, tgID, normalizePhone(msg.Contact.PhoneNumber)); reply != "" {
				_ = b.send(ctx, msg.Chat.ID, reply, removeKeyboard())
				return
			}
			b.afterContact(ctx, msg.Chat.ID)
		}
	case msg.Location != nil:
		if b.OnLocation != nil {
			acc := 0.0
			if msg.Location.Accuracy != nil {
				acc = *msg.Location.Accuracy
			}
			b.OnLocation(ctx, tgID, msg.Location.Lat, msg.Location.Lng, acc)
		}
	case msg.Text == "/admin" || strings.HasPrefix(msg.Text, "/admin@"):
		// Кнопка мини-аппа работает только в личном чате с ботом.
		if link := AdminLink(b.webappURL); link != "" && msg.Chat.ID == tgID && b.OnAdmin != nil && b.OnAdmin(ctx, tgID) {
			_ = b.send(ctx, msg.Chat.ID, "Панель управления Karvon", map[string]any{
				"inline_keyboard": [][]map[string]any{{
					{"text": "Открыть админку", "web_app": map[string]string{"url": link}},
				}},
			})
		}
	case msg.Text == "/start" || strings.HasPrefix(msg.Text, "/start "):
		// По ссылке из приложения приходит "/start <параметр>" — раньше такой
		// текст не распознавался, и бот не отвечал вовсе.
		payload := strings.TrimSpace(strings.TrimPrefix(msg.Text, "/start"))
		if payload != "" && b.OnStart != nil {
			if reply, askContact := b.OnStart(ctx, tgID, payload); reply != "" {
				var kb any = removeKeyboard()
				if askContact {
					kb = contactKeyboard()
				}
				_ = b.send(ctx, msg.Chat.ID, reply, kb)
				return
			}
		}
		b.sendStart(ctx, msg.Chat.ID)
	}
}

func contactKeyboard() map[string]any {
	return map[string]any{
		"keyboard": [][]map[string]any{{
			{"text": "📱 Поделиться номером", "request_contact": true},
		}},
		"resize_keyboard":   true,
		"one_time_keyboard": true,
	}
}

func removeKeyboard() map[string]any { return map[string]any{"remove_keyboard": true} }

func normalizePhone(p string) string {
	if p == "" {
		return p
	}
	if p[0] != '+' {
		return "+" + p
	}
	return p
}

// ── отправка ──

func (b *Bot) sendStart(ctx context.Context, chatID int64) {
	text := "Karvon\n\nЧтобы войти в приложение, поделитесь номером телефона — нажмите кнопку ниже."
	_ = b.send(ctx, chatID, text, contactKeyboard())
}

func (b *Bot) afterContact(ctx context.Context, chatID int64) {
	if b.webappURL != "" {
		kb := map[string]any{
			"inline_keyboard": [][]map[string]any{{
				{"text": "🚛 Открыть приложение", "web_app": map[string]string{"url": b.webappURL}},
			}},
		}
		_ = b.send(ctx, chatID, "Номер получен ✅ Открывайте приложение:", kb)
		return
	}
	_ = b.send(ctx, chatID, "Номер получен ✅ Возвращайтесь в приложение и продолжите вход.", nil)
}

// SendMessage — публичная отправка (уведомления о заявках).
func (b *Bot) SendMessage(ctx context.Context, chatID int64, text string) error {
	if !b.Enabled() {
		return nil
	}
	return b.send(ctx, chatID, text, nil)
}

// Choice — кнопка под вопросом: подпись и что придёт обратно в OnChoice (до 64 байт).
type Choice struct{ Text, Data string }

// SendChoices — вопрос с кнопками, каждая на своей строке.
func (b *Bot) SendChoices(ctx context.Context, chatID int64, text string, choices []Choice) error {
	if !b.Enabled() {
		return nil
	}
	rows := make([][]map[string]any, 0, len(choices))
	for _, c := range choices {
		rows = append(rows, []map[string]any{{"text": c.Text, "callback_data": c.Data}})
	}
	return b.send(ctx, chatID, text, map[string]any{"inline_keyboard": rows})
}

func (b *Bot) handleChoice(ctx context.Context, u update) {
	q := u.Callback
	if q.From == nil {
		return
	}
	result := ""
	if b.OnChoice != nil {
		result = b.OnChoice(ctx, q.From.ID, q.Data)
	}
	answer := map[string]any{"callback_query_id": q.ID}
	if result == "" {
		answer["text"] = "Hozir bo‘lmadi, birozdan keyin urinib ko‘ring · Сейчас не получилось, попробуйте чуть позже"
	}
	_ = b.call(ctx, "answerCallbackQuery", answer) // иначе на кнопке крутится ожидание
	if result != "" && q.Message != nil && q.Message.Chat != nil {
		_ = b.call(ctx, "editMessageText", map[string]any{
			"chat_id": q.Message.Chat.ID, "message_id": q.Message.ID, "text": strings.TrimSpace(q.Message.Text + "\n\n" + result),
		})
	}
}

// SendFile — документ в чат.
func (b *Bot) SendFile(ctx context.Context, chatID int64, name, caption string, data []byte) error {
	if !b.Enabled() {
		return errors.New("бот не настроен")
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("chat_id", strconv.FormatInt(chatID, 10))
	if caption != "" {
		_ = w.WriteField("caption", caption)
	}
	part, err := w.CreateFormFile("document", name)
	if err != nil {
		return err
	}
	_, _ = part.Write(data)
	_ = w.Close()
	return b.post(ctx, "sendDocument", w.FormDataContentType(), &body)
}

// SendWebAppButton — сообщение с кнопкой, открывающей мини-апп на нужном экране.
// open попадает в адрес мини-аппа параметром ?open=… (например, order:<id>).
// Без адреса мини-аппа — обычное сообщение.
func (b *Bot) SendWebAppButton(ctx context.Context, chatID int64, text, button, open string) error {
	if !b.Enabled() {
		return nil
	}
	link := WebAppLink(b.webappURL, open)
	if link == "" {
		return b.send(ctx, chatID, text, nil)
	}
	kb := map[string]any{
		"inline_keyboard": [][]map[string]any{{
			{"text": button, "web_app": map[string]string{"url": link}},
		}},
	}
	return b.send(ctx, chatID, text, kb)
}

// WebAppLink — адрес мини-аппа с параметром open (сохраняет уже имеющиеся параметры).
func WebAppLink(base, open string) string {
	if base == "" {
		return ""
	}
	if open == "" {
		return base
	}
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	q.Set("open", open)
	u.RawQuery = q.Encode()
	return u.String()
}

// AdminLink — адрес панели на том же сайте, где мини-апп.
func AdminLink(webapp string) string {
	u, err := url.Parse(webapp)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/admin/"
}

func (b *Bot) send(ctx context.Context, chatID int64, text string, replyMarkup any) error {
	payload := map[string]any{"chat_id": chatID, "text": text}
	if replyMarkup != nil {
		payload["reply_markup"] = replyMarkup
	}
	return b.call(ctx, "sendMessage", payload)
}

func (b *Bot) call(ctx context.Context, method string, payload map[string]any) error {
	body, _ := json.Marshal(payload)
	return b.post(ctx, method, "application/json", bytes.NewReader(body))
}

func (b *Bot) post(ctx context.Context, method, contentType string, body io.Reader) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.api+"/"+method, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := b.client.Do(req)
	if err != nil {
		// в тексте ошибки http-клиента есть адрес, а в нём – токен бота
		return fmt.Errorf("telegram %s: %s", method, strings.ReplaceAll(err.Error(), b.token, "***"))
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		rb, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("telegram %s: status=%d body=%s", method, resp.StatusCode, string(rb))
	}
	return nil
}

func (b *Bot) getUpdates(ctx context.Context, offset int64) ([]update, error) {
	payload := map[string]any{
		"offset":          offset,
		"timeout":         25,
		"allowed_updates": []string{"message", "edited_message", "callback_query"},
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.api+"/getUpdates", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out struct {
		OK     bool     `json:"ok"`
		Result []update `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if !out.OK {
		return nil, fmt.Errorf("telegram getUpdates not ok")
	}
	return out.Result, nil
}
