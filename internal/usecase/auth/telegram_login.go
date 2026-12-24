package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"sync"
	"time"

	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/otp"
)

// Вход через Telegram, когда SMS не ушло, а номер с ботом ещё не связан.
//
// Приложение получает ссылку на бота с одноразовой меткой. Человек открывает
// бота и делится номером; если номер тот же, что ввели в приложении, бот сразу
// присылает код. Если номер другой — код не уходит, а бот объясняет, какой
// номер надо ввести: иначе человек ждал бы код, который не придёт никогда.

const (
	// TelegramStartPrefix — начало параметра ссылки t.me/<бот>?start=…
	TelegramStartPrefix = "login_"

	tgLoginTTL = 15 * time.Minute
	// Больше стольких ожидающих входов не держим: запись появляется от одного
	// запроса без входа, и без потолка ими можно было бы занять память.
	tgLoginMax = 5000
)

// TelegramLinkError — код можно получить только в Telegram, но номер с ботом
// не связан. Token — метка для ссылки на бота; Reason — почему не SMS:
// sms_unavailable, sms_failed или telegram_link_required (человек сам попросил
// Telegram).
type TelegramLinkError struct {
	Token  string
	Reason string
	Err    error
}

func (e *TelegramLinkError) Error() string {
	if e.Err != nil {
		return "код можно получить только в Telegram (" + e.Reason + "): " + e.Err.Error()
	}
	return "код можно получить только в Telegram (" + e.Reason + ")"
}
func (e *TelegramLinkError) Unwrap() error { return e.Err }

type tgLogin struct {
	token string
	phone string // как его ввели в приложении: по нему же придёт проверка кода
	role  entity.Role
	chat  int64 // Telegram, пришедший по ссылке из приложения; 0 — ещё никто
	exp   time.Time
}

type tgLoginStore struct {
	mu      sync.Mutex
	byToken map[string]*tgLogin
	now     func() time.Time
}

func newTGLoginStore() *tgLoginStore {
	return &tgLoginStore{byToken: map[string]*tgLogin{}, now: time.Now}
}

// add заводит ожидающий вход. На один номер — один: новый запрос заменяет
// прежний, старая ссылка перестаёт работать.
func (s *tgLoginStore) add(phone string, role entity.Role) string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "" // без случайности метку не выдаём: предсказуемая хуже, чем никакая
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	digits := otp.Digits(phone)
	for k, l := range s.byToken {
		if !l.exp.After(now) || otp.Digits(l.phone) == digits {
			delete(s.byToken, k)
		}
	}
	if len(s.byToken) >= tgLoginMax {
		return ""
	}
	s.byToken[token] = &tgLogin{token: token, phone: phone, role: role, exp: now.Add(tgLoginTTL)}
	return token
}

// bind запоминает, какой Telegram пришёл по ссылке. Возвращает вход или nil,
// если метка неизвестна или устарела.
func (s *tgLoginStore) bind(token string, chat int64) *tgLogin {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.byToken[token]
	if l == nil || !l.exp.After(s.now()) {
		return nil
	}
	l.chat = chat
	return l
}

// forChat — вход, по ссылке которого пришёл этот Telegram.
func (s *tgLoginStore) forChat(chat int64) *tgLogin {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	var found *tgLogin
	for _, l := range s.byToken {
		if l.chat == chat && l.exp.After(now) && (found == nil || l.exp.After(found.exp)) {
			found = l
		}
	}
	return found
}

// forPhone — вход, ожидающий этот номер (человек открыл бота сам, не по ссылке).
func (s *tgLoginStore) forPhone(phone string) *tgLogin {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	digits := otp.Digits(phone)
	for _, l := range s.byToken {
		if l.exp.After(now) && otp.Digits(l.phone) == digits {
			return l
		}
	}
	return nil
}

func (s *tgLoginStore) done(l *tgLogin) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byToken, l.token)
}

// samePhone — один и тот же номер, как бы его ни записали: с плюсом, пробелами, скобками.
func samePhone(a, b string) bool {
	da, db := otp.Digits(a), otp.Digits(b)
	return da != "" && da == db
}

// maskPhone прячет середину номера: в чат уходит то, что ввели в приложении,
// а ссылку на бота могли переслать другому человеку.
func maskPhone(p string) string {
	d := otp.Digits(p)
	if len(d) < 7 {
		return "+" + d
	}
	return "+" + d[:len(d)-7] + " ••• •• " + d[len(d)-2:]
}

// prettyPhone — номер для чтения: +998 90 123 45 67 (для других стран — как есть).
func prettyPhone(p string) string {
	d := otp.Digits(p)
	if len(d) == 12 && strings.HasPrefix(d, "998") {
		return "+" + d[:3] + " " + d[3:5] + " " + d[5:8] + " " + d[8:10] + " " + d[10:]
	}
	return "+" + d
}

func otpTelegramText(code string) string {
	return "Ваш код для входа: " + code + "\n\nНикому его не сообщайте."
}

// awaitTelegram заводит ожидающий вход и возвращает ошибку со ссылочной меткой.
func (uc *authUseCase) awaitTelegram(phone string, role entity.Role, reason string, cause error) error {
	return &TelegramLinkError{Token: uc.tgLogins.add(phone, role), Reason: reason, Err: cause}
}

// telegramOn — код вообще можно отправлять в Telegram.
func (uc *authUseCase) telegramOn() bool { return uc.tgSender != nil && uc.telegramRepo != nil }

// TelegramStart — человек открыл бота по ссылке из приложения (/start login_…).
// Возвращает ответ бота и нужно ли показать кнопку "Поделиться номером".
// Пустой ответ — обычное приветствие.
func (uc *authUseCase) TelegramStart(ctx context.Context, telegramID int64, payload string) (string, bool) {
	if !strings.HasPrefix(payload, TelegramStartPrefix) || !uc.telegramOn() {
		return "", true
	}
	l := uc.tgLogins.bind(strings.TrimPrefix(payload, TelegramStartPrefix), telegramID)
	if l == nil {
		return "Ссылка для входа устарела. Вернитесь в приложение и запросите код ещё раз.", false
	}
	// Этот Telegram уже делился номером — второй раз просить незачем.
	if known, err := uc.telegramRepo.GetPhoneByTelegramID(ctx, telegramID); err == nil && known != "" {
		if samePhone(known, l.phone) {
			return uc.telegramCode(ctx, l), false
		}
		return mismatchText(known, l.phone) + "\n\nЕсли номер этого Telegram изменился – поделитесь им ещё раз кнопкой ниже.", true
	}
	return "Чтобы получить код для входа в приложение, поделитесь номером – нажмите кнопку ниже.\n\n" +
		"Код придёт, если номер этого Telegram совпадает с тем, что вы ввели в приложении: " + maskPhone(l.phone) + ".", true
}

// TelegramContact — человек поделился с ботом своим номером. Если приложение
// ждёт вход по этому номеру, возвращает сообщение с кодом; если ждёт другой
// номер — объяснение. Пустой ответ — обычное "номер получен".
func (uc *authUseCase) TelegramContact(ctx context.Context, telegramID int64, phone string) string {
	if !uc.telegramOn() {
		return ""
	}
	if l := uc.tgLogins.forChat(telegramID); l != nil {
		if !samePhone(l.phone, phone) {
			return mismatchText(phone, l.phone)
		}
		return uc.telegramCode(ctx, l)
	}
	if l := uc.tgLogins.forPhone(phone); l != nil {
		return uc.telegramCode(ctx, l)
	}
	return ""
}

func mismatchText(telegramPhone, appPhone string) string {
	return "Номера не совпадают, поэтому код не отправлен.\n\n" +
		"Номер этого Telegram: " + prettyPhone(telegramPhone) + "\n" +
		"В приложении введён: " + maskPhone(appPhone) + "\n\n" +
		"Вернитесь в приложение и введите " + prettyPhone(telegramPhone) +
		" – тогда код придёт сюда. Или откройте бота в том Telegram, где номер такой же, как в приложении."
}

// telegramCode создаёт код для ожидающего входа и возвращает сообщение с ним.
// Код записывается под тем номером, который ввели в приложении: именно его
// приложение пришлёт на проверку.
func (uc *authUseCase) telegramCode(ctx context.Context, l *tgLogin) string {
	if _, reason := uc.sendLimiter.Allow(l.phone, false); reason != "" {
		return "Код уже отправлен чуть раньше – посмотрите выше в этом чате. Новый можно запросить в приложении через минуту."
	}
	code := uc.otpGen.Generate()
	if code == "" {
		return "Не получилось создать код. Вернитесь в приложение и запросите его ещё раз."
	}
	if err := uc.otpRepo.Create(ctx, entity.NewOTP(l.phone, code, entity.OTPChannelTelegram)); err != nil {
		return "Не получилось создать код. Вернитесь в приложение и запросите его ещё раз."
	}
	uc.tgLogins.done(l)
	return "Номер подтверждён ✅\n\n" + otpTelegramText(code) + "\n\nВведите его в приложении."
}
