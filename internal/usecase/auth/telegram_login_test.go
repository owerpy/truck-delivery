package auth

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/otp"
	"github.com/truck-delivery/platform/pkg/sms"
)

// Подставные хранилища: только то, чем пользуется отправка кода.

type fakeUsers struct {
	repository.UserRepository
	have map[string]bool
}

func (f *fakeUsers) GetByPhone(_ context.Context, phone string) (*entity.User, error) {
	if f.have[phone] {
		return &entity.User{Phone: phone}, nil
	}
	return nil, errors.New("not found")
}
func (f *fakeUsers) GetByPhoneAndRole(_ context.Context, phone string, _ entity.Role) (*entity.User, error) {
	return f.GetByPhone(context.Background(), phone)
}
func (f *fakeUsers) Create(_ context.Context, u *entity.User) error {
	f.have[u.Phone] = true
	return nil
}

type fakeOTPs struct {
	repository.OTPRepository
	rows []*entity.OTP
}

func (f *fakeOTPs) Create(_ context.Context, o *entity.OTP) error {
	f.rows = append(f.rows, o)
	return nil
}
func (f *fakeOTPs) GetLatestByPhone(_ context.Context, phone string) (*entity.OTP, error) {
	for i := len(f.rows) - 1; i >= 0; i-- {
		if f.rows[i].Phone == phone {
			return f.rows[i], nil
		}
	}
	return nil, errors.New("not found")
}

// Привязки Telegram: как в базе, номер ищется по цифрам.
type fakeTGRepo struct {
	repository.TelegramRepository
	contacts map[int64]string
}

func (f *fakeTGRepo) GetTelegramIDByPhone(_ context.Context, phone string) (int64, bool) {
	for id, p := range f.contacts {
		if otp.Digits(p) == otp.Digits(phone) {
			return id, true
		}
	}
	return 0, false
}
func (f *fakeTGRepo) GetPhoneByTelegramID(_ context.Context, id int64) (string, error) {
	if p, ok := f.contacts[id]; ok {
		return p, nil
	}
	return "", errors.New("not found")
}

type fakeSMS struct {
	err  error
	sent []string
}

func (f *fakeSMS) Send(_ context.Context, phone, _ string) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, phone)
	return nil
}

type fakeBot struct {
	err  error
	msgs map[int64][]string
}

func (f *fakeBot) SendMessage(_ context.Context, chat int64, text string) error {
	if f.err != nil {
		return f.err
	}
	f.msgs[chat] = append(f.msgs[chat], text)
	return nil
}

type stand struct {
	uc   *authUseCase
	otps *fakeOTPs
	tg   *fakeTGRepo
	sms  *fakeSMS
	bot  *fakeBot
}

func newStand() *stand {
	s := &stand{
		otps: &fakeOTPs{},
		tg:   &fakeTGRepo{contacts: map[int64]string{}},
		sms:  &fakeSMS{},
		bot:  &fakeBot{msgs: map[int64][]string{}},
	}
	s.uc = &authUseCase{
		userRepo:     &fakeUsers{have: map[string]bool{}},
		otpRepo:      s.otps,
		smsSvc:       s.sms,
		otpGen:       otp.NewGenerator(),
		reviewLogins: otp.ReviewLogins{},
		limiter:      otp.NewLimiter(5, 15*time.Minute),
		sendLimiter:  otp.NewSendLimiter(time.Minute, 5, 10, 1000),
		tgLogins:     newTGLoginStore(),
		telegramRepo: s.tg,
		tgSender:     s.bot,
	}
	return s
}

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

// codeIn достаёт шестизначный код из сообщения бота.
func codeIn(t *testing.T, text string) string {
	t.Helper()
	c := sixDigits.FindString(text)
	if c == "" {
		t.Fatalf("в сообщении нет кода: %q", text)
	}
	return c
}

// valid — этим кодом по этому номеру сейчас можно войти.
func (s *stand) valid(phone, code string) bool {
	o, err := s.otps.GetLatestByPhone(context.Background(), phone)
	return err == nil && o.IsValid(code)
}

const (
	phone    = "+998901234567"
	phoneAlt = "+998 90 123-45-67" // тот же номер, как его могли ввести руками
	other    = "+998935550011"
	chatA    = int64(7001)
)

var errEskiz = errors.New("eskiz: ответ 400: текст не прошёл модерацию")

func TestSMSFailedAndLinked_CodeGoesToTelegram(t *testing.T) {
	for name, smsErr := range map[string]error{"Eskiz отказал": errEskiz, "SMS не подключены": sms.ErrNotConfigured} {
		t.Run(name, func(t *testing.T) {
			s := newStand()
			s.tg.contacts[chatA] = phone
			s.sms.err = smsErr
			// Человек сам попросил SMS — иначе код и так ушёл бы в Telegram.
			sent, err := s.uc.SendOTP(context.Background(), phoneAlt, entity.RoleDriver, "sms")
			if err != nil {
				t.Fatalf("вход не должен ломаться: %v", err)
			}
			if sent.Channel != "telegram" || !sent.SMSFailed {
				t.Fatalf("ждали telegram с пометкой о сбое SMS, получили %+v", sent)
			}
			if len(s.bot.msgs[chatA]) != 1 {
				t.Fatalf("в Telegram должно прийти одно сообщение, пришло %d", len(s.bot.msgs[chatA]))
			}
			if code := codeIn(t, s.bot.msgs[chatA][0]); !s.valid(phoneAlt, code) {
				t.Fatalf("код из Telegram %s не подходит", code)
			}
			if last, _ := s.otps.GetLatestByPhone(context.Background(), phoneAlt); last.Channel != entity.OTPChannelTelegram {
				t.Fatalf("в базе должно быть видно, что код ушёл в Telegram, а там %s", last.Channel)
			}
		})
	}
}

func TestSMSWorks_NothingChanges(t *testing.T) {
	s := newStand()
	sent, err := s.uc.SendOTP(context.Background(), phone, entity.RoleCustomer, "")
	if err != nil || sent.Channel != "sms" || sent.SMSFailed || len(s.sms.sent) != 1 {
		t.Fatalf("без Telegram и при рабочем SMS код идёт по SMS: %+v %v", sent, err)
	}
	s2 := newStand()
	s2.tg.contacts[chatA] = phone
	sent, err = s2.uc.SendOTP(context.Background(), phone, entity.RoleCustomer, "")
	if err != nil || sent.Channel != "telegram" || sent.SMSFailed || len(s2.sms.sent) != 0 {
		t.Fatalf("привязанный номер получает код в Telegram без SMS: %+v %v", sent, err)
	}
}

func TestSMSFailedNotLinked_BotSendsCodeAfterContact(t *testing.T) {
	s := newStand()
	s.sms.err = errEskiz
	_, err := s.uc.SendOTP(context.Background(), phoneAlt, entity.RoleCustomer, "")
	var tl *TelegramLinkError
	if !errors.As(err, &tl) || tl.Reason != "sms_failed" || tl.Token == "" {
		t.Fatalf("ждали предложение связать Telegram, получили %v", err)
	}
	if !errors.Is(err, errEskiz) {
		t.Fatalf("причина отказа Eskiz должна сохраняться для лога: %v", err)
	}

	// Человек открыл бота по ссылке из приложения.
	reply, ask := s.uc.TelegramStart(context.Background(), chatA, TelegramStartPrefix+tl.Token)
	if !ask || !strings.Contains(reply, "поделитесь номером") || !strings.Contains(reply, "67") || strings.Contains(reply, "123") {
		t.Fatalf("бот должен попросить номер и напомнить, какой ждёт (без середины номера): %q ask=%v", reply, ask)
	}
	// Поделился номером — формат у Telegram свой, номер тот же.
	s.tg.contacts[chatA] = phone
	reply = s.uc.TelegramContact(context.Background(), chatA, phone)
	if code := codeIn(t, reply); !s.valid(phoneAlt, code) {
		t.Fatalf("код из бота %s должен подходить к номеру, как его ввели в приложении", code)
	}
	// Вход закрыт: второй раз код сам по себе не приходит.
	if again := s.uc.TelegramContact(context.Background(), chatA, phone); again != "" {
		t.Fatalf("после выдачи кода бот отвечает как обычно, а ответил %q", again)
	}
}

func TestNumbersDiffer_NoCodeAndClearReason(t *testing.T) {
	s := newStand()
	s.sms.err = sms.ErrNotConfigured
	_, err := s.uc.SendOTP(context.Background(), phone, entity.RoleCustomer, "sms")
	var tl *TelegramLinkError
	if !errors.As(err, &tl) || tl.Reason != "sms_unavailable" {
		t.Fatalf("ждали предложение связать Telegram: %v", err)
	}
	before := len(s.otps.rows)
	s.uc.TelegramStart(context.Background(), chatA, TelegramStartPrefix+tl.Token)
	reply := s.uc.TelegramContact(context.Background(), chatA, other)
	if sixDigits.MatchString(strings.ReplaceAll(reply, " ", "")) && strings.Contains(reply, "код для входа") {
		t.Fatalf("на чужой номер код уходить не должен: %q", reply)
	}
	if !strings.Contains(reply, "не совпадают") || !strings.Contains(reply, "+998 93 555 00 11") || !strings.Contains(reply, "••• •• 67") {
		t.Fatalf("бот должен назвать номер этого Telegram и напомнить введённый: %q", reply)
	}
	if len(s.otps.rows) != before {
		t.Fatal("при несовпадении номера новый код создаваться не должен")
	}
	// Тот же человек открывает бота с правильного Telegram — код приходит.
	const chatB = int64(7002)
	s.uc.TelegramStart(context.Background(), chatB, TelegramStartPrefix+tl.Token)
	if code := codeIn(t, s.uc.TelegramContact(context.Background(), chatB, phone)); !s.valid(phone, code) {
		t.Fatal("с совпадающим номером код должен прийти")
	}
}

func TestBotOpenedByHand_PendingFoundByPhone(t *testing.T) {
	s := newStand()
	s.sms.err = errEskiz
	if _, err := s.uc.SendOTP(context.Background(), phone, entity.RoleDriver, ""); err == nil {
		t.Fatal("SMS не ушло — должна быть ошибка со ссылкой")
	}
	// Старое приложение ссылку не покажет: человек находит бота сам.
	if code := codeIn(t, s.uc.TelegramContact(context.Background(), chatA, phoneAlt)); !s.valid(phone, code) {
		t.Fatal("код должен прийти и без ссылки, по совпавшему номеру")
	}
	// Никто входа не ждёт — бот отвечает как обычно.
	if reply := s.uc.TelegramContact(context.Background(), 7999, other); reply != "" {
		t.Fatalf("без ожидающего входа особого ответа нет: %q", reply)
	}
}

func TestAskTelegramExplicitly(t *testing.T) {
	// Номер не связан: SMS не шлём вовсе, предлагаем бота.
	s := newStand()
	_, err := s.uc.SendOTP(context.Background(), phone, entity.RoleCustomer, "telegram")
	var tl *TelegramLinkError
	if !errors.As(err, &tl) || tl.Reason != "telegram_link_required" || tl.Token == "" {
		t.Fatalf("ждали telegram_link_required: %v", err)
	}
	if len(s.sms.sent) != 0 {
		t.Fatal("человек просил Telegram — SMS уходить не должно")
	}
	// Номер связан: код в Telegram.
	s2 := newStand()
	s2.tg.contacts[chatA] = phone
	sent, err := s2.uc.SendOTP(context.Background(), phone, entity.RoleCustomer, "telegram")
	if err != nil || sent.Channel != "telegram" || sent.SMSFailed {
		t.Fatalf("связанный номер: %+v %v", sent, err)
	}
}

func TestBothChannelsDown_HonestError(t *testing.T) {
	s := newStand()
	s.tg.contacts[chatA] = phone
	s.sms.err = errEskiz
	s.bot.err = errors.New("bot was blocked by the user")
	_, err := s.uc.SendOTP(context.Background(), phone, entity.RoleCustomer, "sms")
	var de *DeliveryError
	if !errors.As(err, &de) {
		t.Fatalf("оба канала не работают — честная ошибка доставки, а не %v", err)
	}
	s.sms.err = sms.ErrNotConfigured
	if _, err = s.uc.SendOTP(context.Background(), phone, entity.RoleCustomer, "sms"); !errors.Is(err, ErrSMSUnavailable) && !isRate(err) {
		t.Fatalf("SMS не подключены и бот недоступен: %v", err)
	}
}

func isRate(err error) bool { var rl *RateLimitError; return errors.As(err, &rl) }

func TestLinkAlreadyKnownTelegram(t *testing.T) {
	s := newStand()
	s.sms.err = errEskiz
	_, err := s.uc.SendOTP(context.Background(), phone, entity.RoleCustomer, "")
	var tl *TelegramLinkError
	if !errors.As(err, &tl) {
		t.Fatal(err)
	}
	// Этот Telegram уже делился другим номером: сразу объясняем, не дожидаясь контакта.
	s.tg.contacts[chatA] = other
	reply, ask := s.uc.TelegramStart(context.Background(), chatA, TelegramStartPrefix+tl.Token)
	if !ask || !strings.Contains(reply, "не совпадают") {
		t.Fatalf("ждали объяснение и кнопку: %q ask=%v", reply, ask)
	}
}

func TestStoreTokenRules(t *testing.T) {
	st := newTGLoginStore()
	now := time.Now()
	st.now = func() time.Time { return now }
	a := st.add(phone, entity.RoleCustomer)
	b := st.add(phoneAlt, entity.RoleCustomer) // тот же номер — прежняя ссылка гаснет
	if a == "" || b == "" || a == b {
		t.Fatalf("метки должны быть разными и непустыми: %q %q", a, b)
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{20,}$`).MatchString(b) || len(TelegramStartPrefix+b) > 64 {
		t.Fatalf("метка должна проходить в параметр ссылки Telegram: %q", b)
	}
	if st.bind(a, 1) != nil {
		t.Fatal("старая ссылка на тот же номер работать не должна")
	}
	if st.bind("чужая-метка", 1) != nil || st.bind(b, 1) == nil {
		t.Fatal("подходит только выданная метка")
	}
	now = now.Add(tgLoginTTL + time.Second)
	if st.bind(b, 1) != nil || st.forChat(1) != nil || st.forPhone(phone) != nil {
		t.Fatal("через 15 минут ссылка и ожидание входа гаснут")
	}
	// Потолок: лишние входы не заводятся, память не растёт.
	for i := 0; i < tgLoginMax+50; i++ {
		st.add("+99890"+uuid.NewString(), entity.RoleCustomer)
	}
	if len(st.byToken) > tgLoginMax {
		t.Fatalf("ожидающих входов больше потолка: %d", len(st.byToken))
	}
}

func TestStartWithForeignPayloadIsPlainStart(t *testing.T) {
	s := newStand()
	if reply, ask := s.uc.TelegramStart(context.Background(), chatA, "promo2026"); reply != "" || !ask {
		t.Fatalf("чужой параметр — обычное приветствие: %q", reply)
	}
	if reply, _ := s.uc.TelegramStart(context.Background(), chatA, TelegramStartPrefix+"нет-такой"); !strings.Contains(reply, "устарела") {
		t.Fatalf("неизвестная метка — просьба запросить код заново: %q", reply)
	}
}
