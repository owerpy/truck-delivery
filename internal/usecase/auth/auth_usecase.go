package auth

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/truck-delivery/platform/internal/domain/entity"
	domainerrors "github.com/truck-delivery/platform/internal/domain/errors"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/pkg/jwt"
	"github.com/truck-delivery/platform/pkg/otp"
	"github.com/truck-delivery/platform/pkg/sms"
)

type UseCase interface {
	// SendOTP отправляет код. prefer: "" — сам выбор (Telegram, если номер
	// связан с ботом, иначе SMS), "sms" — сначала SMS, "telegram" — только
	// Telegram (SMS не пришло). Если SMS не ушло, код уходит в Telegram; если
	// номер с ботом не связан — возвращается *TelegramLinkError со ссылочной меткой.
	SendOTP(ctx context.Context, phone string, role entity.Role, prefer string) (OTPSent, error)
	// TelegramStart и TelegramContact — вход через бота, когда SMS не ушло
	// (см. telegram_login.go).
	TelegramStart(ctx context.Context, telegramID int64, payload string) (string, bool)
	TelegramContact(ctx context.Context, telegramID int64, phone string) string
	VerifyOTP(ctx context.Context, phone, code string, role entity.Role) (*TokenPair, error)
	RegisterCustomer(ctx context.Context, in RegisterCustomerInput) (*entity.User, error)
	IssueTokens(ctx context.Context, user *entity.User) (*TokenPair, error)
	RegisterDriver(ctx context.Context, in RegisterDriverInput) (*entity.User, error)
	RegisterFleetOwner(ctx context.Context, in RegisterFleetOwnerInput) (*entity.User, error)
	RefreshToken(ctx context.Context, refreshToken string) (*TokenPair, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (*entity.User, error)
	UpdateProfile(ctx context.Context, id uuid.UUID, fullName string, companyName *string, region, phone string) (*entity.User, error)
	RefreshInviteCode(ctx context.Context, id uuid.UUID) (string, error)
	TelegramAuth(ctx context.Context, telegramID int64, role entity.Role) (*TokenPair, error)

	// DeleteAccount — удаление аккаунта по требованию пользователя.
	DeleteAccount(ctx context.Context, id uuid.UUID) error
	// SetTelegramSender подключает бота для отправки кодов в Telegram.
	SetTelegramSender(s TelegramSender)
	// RequestDeletion — заявка на удаление с сайта (приложение уже удалено).
	RequestDeletion(ctx context.Context, phone, note string) error
}

// OTPSent — куда ушёл код. SMSFailed — человек ждал SMS, но оно не ушло, и
// код отправлен в Telegram: приложение должно сказать об этом прямо.
type OTPSent struct {
	Channel   string
	SMSFailed bool
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IsRegistered bool   `json:"is_registered"`
}

// ─── Input types ─────────────────────────────────────────────────────────────

type RegisterCustomerInput struct {
	Phone       string
	FullName    string
	CompanyName *string
	Region      string
	UserType    entity.UserType
}

type RegisterDriverInput struct {
	Phone       string
	FullName    string
	Region      string
	LicenseNo   string
	VehicleType entity.VehicleType
	CapacityKg  float64
	VolumeM3    float64
	PlateNumber string
	Model       string
}

type RegisterFleetOwnerInput struct {
	Phone       string
	FullName    string
	CompanyName string
	Region      string
}

// ─── Implementation ───────────────────────────────────────────────────────────

type authUseCase struct {
	userRepo     repository.UserRepository
	driverRepo   repository.DriverRepository
	vehicleRepo  repository.VehicleRepository
	otpRepo      repository.OTPRepository
	fleetRepo    repository.FleetRepository
	jwtSvc       *jwt.Service
	smsSvc       sms.Sender
	otpGen       *otp.Generator
	reviewLogins otp.ReviewLogins // постоянные коды для проверяющих магазинов
	limiter      *otp.Limiter     // защита от перебора кода
	sendLimiter  *otp.SendLimiter // защита от частых отправок и SMS-накрутки
	smsText      string           // шаблон SMS, одобренный в Eskiz; {code} — код
	tgSender     TelegramSender
	tgLogins     *tgLoginStore // входы, ожидающие номер в Telegram
	accessTTL    time.Duration
	refreshTTL   time.Duration
	telegramRepo repository.TelegramRepository
}

// TelegramSender — то, через что уходит код в Telegram. Интерфейс, а не
// конкретный бот, чтобы usecase не зависел от его реализации.
type TelegramSender interface {
	SendMessage(ctx context.Context, chatID int64, text string) error
}

func New(
	userRepo repository.UserRepository,
	driverRepo repository.DriverRepository,
	vehicleRepo repository.VehicleRepository,
	otpRepo repository.OTPRepository,
	fleetRepo repository.FleetRepository,
	jwtSvc *jwt.Service,
	smsSvc sms.Sender,
	telegramRepo repository.TelegramRepository,
	accessTTL, refreshTTL time.Duration,
) UseCase {
	// Нулевые значения означают, что настройки не передали — берём разумные,
	// чтобы вход не ломался молча.
	if accessTTL <= 0 {
		accessTTL = 24 * time.Hour
	}
	if refreshTTL <= 0 {
		refreshTTL = 30 * 24 * time.Hour
	}
	return &authUseCase{
		userRepo:     userRepo,
		driverRepo:   driverRepo,
		vehicleRepo:  vehicleRepo,
		otpRepo:      otpRepo,
		fleetRepo:    fleetRepo,
		jwtSvc:       jwtSvc,
		smsSvc:       smsSvc,
		otpGen:       otp.NewGenerator(),
		reviewLogins: otp.LoadReviewLogins(),
		limiter:      otp.NewLimiter(5, 15*time.Minute),
		sendLimiter: otp.NewSendLimiter(
			time.Duration(envInt("OTP_RESEND_SECONDS", 60))*time.Second,
			envInt("SMS_PER_PHONE_HOUR", 5),
			envInt("SMS_PER_PHONE_DAY", 10),
			envInt("SMS_DAILY_LIMIT", 1000),
		),
		smsText:      os.Getenv("SMS_OTP_TEXT"),
		tgLogins:     newTGLoginStore(),
		telegramRepo: telegramRepo,
		accessTTL:    accessTTL,
		refreshTTL:   refreshTTL,
	}
}

// SetTelegramSender подключает бота после сборки usecase: в main он создаётся
// позже, а менять там порядок ради этого рискованнее, чем добавить сеттер.
func (uc *authUseCase) SetTelegramSender(s TelegramSender) { uc.tgSender = s }

// createPendingUser — создаёт «черновой» аккаунт (ожидает регистрации) для роли.
func (uc *authUseCase) createPendingUser(ctx context.Context, phone string, role entity.Role) error {
	newUser := &entity.User{
		ID:         uuid.New(),
		Phone:      phone,
		Role:       role,
		UserType:   entity.UserTypeIndividual,
		Status:     entity.UserStatusPending,
		IsVerified: true, // номер подтверждён Telegram — OTP не нужен
		InviteCode: entity.GenerateInviteCode(),
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	if err := uc.userRepo.Create(ctx, newUser); err != nil {
		return fmt.Errorf("create pending user: %w", err)
	}
	return nil
}

// RateLimitError — код запрашивают слишком часто. RetryAfter — через сколько
// можно снова: приложение показывает обратный отсчёт.
type RateLimitError struct {
	RetryAfter time.Duration
	Reason     otp.LimitReason
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("слишком частые запросы кода (%s), повторите через %s", e.Reason, e.RetryAfter.Round(time.Second))
}

// ErrSMSUnavailable — SMS на сервере не подключены, а Telegram у номера нет
// (или человек сам выбрал SMS). Войти можно через Telegram-бота.
var ErrSMSUnavailable = errors.New("sms недоступны")

// DeliveryError — SMS не ушло: Eskiz отказал или не ответил.
type DeliveryError struct{ Err error }

func (e *DeliveryError) Error() string {
	return "код не удалось доставить: " + e.Err.Error()
}
func (e *DeliveryError) Unwrap() error { return e.Err }

// SendOTP отправляет код и возвращает канал, которым он ушёл: telegram или sms.
// Канал возвращается, а не угадывается потом, потому что бот может не
// достучаться, и тогда код уходит в SMS, а Eskiz может отказать, и тогда код
// уходит в Telegram — человеку надо сказать правду.
func (uc *authUseCase) SendOTP(ctx context.Context, phone string, role entity.Role, prefer string) (OTPSent, error) {
	// Старое приложение роль не шлёт. Чтобы не ломать вход существующим
	// водителям/владельцам и не плодить дубли — при пустой роли ищем по телефону.
	if role == "" {
		if _, err := uc.userRepo.GetByPhone(ctx, phone); err == nil {
			// Аккаунт с таким телефоном уже есть — просто отправим код ниже.
		} else {
			// Совсем новый номер — заводим заказчика (как было раньше).
			role = entity.RoleCustomer
			if createErr := uc.createPendingUser(ctx, phone, role); createErr != nil {
				return OTPSent{}, createErr
			}
		}
	} else {
		if _, err := uc.userRepo.GetByPhoneAndRole(ctx, phone, role); err != nil {
			// Нет аккаунта под эту роль — создаём «черновой» именно для неё.
			if createErr := uc.createPendingUser(ctx, phone, role); createErr != nil {
				return OTPSent{}, createErr
			}
		}
	}

	// Номер проверяющего Google Play / App Store: код постоянный, никуда не
	// отправляем — проверяющий берёт его из анкеты магазина. Лимиты не
	// применяем: проверяющий может входить много раз подряд.
	if code, ok := uc.reviewLogins.Code(phone); ok {
		if err := uc.otpRepo.Create(ctx, entity.NewOTP(phone, code, entity.OTPChannelSMS)); err != nil {
			return OTPSent{}, fmt.Errorf("SendOTP create: %w", err)
		}
		return OTPSent{Channel: string(entity.OTPChannelSMS)}, nil
	}

	// Если человек делился номером с ботом — шлём код в Telegram: доходит
	// мгновенно и ничего не стоит. SMS — для тех, кто ботом не пользуется,
	// и для тех, кто сам попросил SMS (нет Telegram под рукой, бот не пишет).
	wantSMS := strings.EqualFold(strings.TrimSpace(prefer), string(entity.OTPChannelSMS))
	wantTG := strings.EqualFold(strings.TrimSpace(prefer), string(entity.OTPChannelTelegram))
	var tgID int64
	linked := false
	if uc.telegramOn() {
		tgID, linked = uc.telegramRepo.GetTelegramIDByPhone(ctx, phone)
	}
	channel := entity.OTPChannelSMS
	if !wantSMS && linked {
		channel = entity.OTPChannelTelegram
	}
	// Человек просит код в Telegram (SMS не пришло), а номер с ботом не связан.
	// Ещё одно SMS не поможет — ждём, пока он поделится номером в боте.
	if wantTG && !linked && uc.telegramOn() {
		return OTPSent{}, uc.awaitTelegram(phone, role, "telegram_link_required", nil)
	}

	if wait, reason := uc.sendLimiter.Allow(phone, channel == entity.OTPChannelSMS); reason != "" {
		return OTPSent{}, &RateLimitError{RetryAfter: wait, Reason: reason}
	}

	code := uc.otpGen.Generate()
	if code == "" {
		// Генератор не смог получить случайность. Пустой код принял бы кто
		// угодно, поэтому лучше честно не пустить никого.
		return OTPSent{}, fmt.Errorf("SendOTP: не удалось сгенерировать код")
	}

	tgFailed := false
	if channel == entity.OTPChannelTelegram {
		if err := uc.tgSender.SendMessage(ctx, tgID, otpTelegramText(code)); err != nil {
			// Бот не достучался (человек заблокировал его или удалил чат) —
			// не оставляем вход сломанным, уходим в SMS. Канал меняем до
			// записи, чтобы в базе не осталось следа об отправке,
			// которой не было. Лимиты SMS проверяем и здесь.
			tgFailed = true
			channel = entity.OTPChannelSMS
			if wait, reason := uc.sendLimiter.AllowSMS(phone); reason != "" {
				return OTPSent{}, &RateLimitError{RetryAfter: wait, Reason: reason}
			}
		}
	}

	o := entity.NewOTP(phone, code, channel)
	if err := uc.otpRepo.Create(ctx, o); err != nil {
		return OTPSent{}, fmt.Errorf("SendOTP create: %w", err)
	}
	if channel == entity.OTPChannelTelegram {
		return OTPSent{Channel: string(entity.OTPChannelTelegram)}, nil
	}
	if err := uc.smsSvc.Send(ctx, phone, sms.OTPText(uc.smsText, code)); err != nil {
		// SMS не ушло — не засчитываем его в лимиты: человек не виноват.
		uc.sendLimiter.Undo(phone)
		reason := "sms_failed"
		if errors.Is(err, sms.ErrNotConfigured) {
			reason = "sms_unavailable"
		}
		// Eskiz не работает, а номер связан с ботом — отправляем тот же код
		// туда: человеку всё равно, каким путём он придёт.
		if linked && !tgFailed {
			if tgErr := uc.tgSender.SendMessage(ctx, tgID, otpTelegramText(code)); tgErr == nil {
				// Отмечаем отправку в Telegram для паузы; саму отправку пауза не
				// останавливает: прежний код уже заменён новым, и без него не войти.
				_, _ = uc.sendLimiter.Allow(phone, false)
				// Отдельная запись — чтобы в базе было видно, куда код ушёл на самом деле.
				if cerr := uc.otpRepo.Create(ctx, entity.NewOTP(phone, code, entity.OTPChannelTelegram)); cerr != nil {
					return OTPSent{}, fmt.Errorf("SendOTP create: %w", cerr)
				}
				return OTPSent{Channel: string(entity.OTPChannelTelegram), SMSFailed: true}, nil
			}
		}
		// Номер с ботом не связан — предложим связать: код придёт туда.
		if !linked && uc.telegramOn() {
			return OTPSent{}, uc.awaitTelegram(phone, role, reason, err)
		}
		if reason == "sms_unavailable" {
			return OTPSent{}, ErrSMSUnavailable
		}
		return OTPSent{}, &DeliveryError{Err: err}
	}
	return OTPSent{Channel: string(entity.OTPChannelSMS)}, nil
}

// envInt — число из окружения; пусто или мусор — значение по умолчанию.
// 0 и меньше отключает соответствующий лимит.
func envInt(key string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil {
		return v
	}
	return def
}

// LastOTPChannel — куда ушёл код последнего запроса по номеру. Нужно, чтобы
// на экране ввода написать «код в Telegram», а не «код из SMS»: иначе человек
// будет ждать сообщение не там.
func (uc *authUseCase) LastOTPChannel(ctx context.Context, phone string) string {
	if uc.tgSender != nil && uc.telegramRepo != nil {
		if _, ok := uc.telegramRepo.GetTelegramIDByPhone(ctx, phone); ok {
			return string(entity.OTPChannelTelegram)
		}
	}
	return string(entity.OTPChannelSMS)
}

func (uc *authUseCase) VerifyOTP(ctx context.Context, phone, code string, role entity.Role) (*TokenPair, error) {
	// Пять неверных кодов подряд — номер блокируется на 15 минут: без этого
	// шестизначный код перебирается за минуты.
	if uc.limiter.Blocked(phone) {
		return nil, domainerrors.ErrTooManyAttempts
	}
	o, err := uc.otpRepo.GetLatestByPhone(ctx, phone)
	if err != nil {
		uc.limiter.Fail(phone)
		return nil, domainerrors.ErrOTPInvalid
	}

	if !o.IsValid(code) {
		if uc.limiter.Fail(phone) {
			return nil, domainerrors.ErrTooManyAttempts
		}
		return nil, domainerrors.ErrOTPInvalid
	}
	uc.limiter.Success(phone)

	if err := uc.otpRepo.MarkUsed(ctx, o.ID); err != nil {
		return nil, fmt.Errorf("VerifyOTP mark used: %w", err)
	}

	// Роль передаёт только новое приложение. Старое (уже установленное) роль
	// не шлёт — тогда ищем аккаунт по телефону (обратная совместимость), иначе
	// водители/владельцы на старой версии не смогли бы войти.
	var user *entity.User
	if role == "" {
		user, err = uc.userRepo.GetByPhone(ctx, phone)
	} else {
		user, err = uc.userRepo.GetByPhoneAndRole(ctx, phone, role)
	}
	if err != nil {
		return nil, fmt.Errorf("VerifyOTP get user: %w", err)
	}

	if user.Status == entity.UserStatusBlocked {
		return nil, domainerrors.ErrForbidden
	}
	// Вход в панель — только с явной ролью admin: там проверяют пароль.
	// Без роли нашёлся бы тот же аккаунт, но уже без пароля.
	if user.Role == entity.RoleAdmin && role != entity.RoleAdmin {
		return nil, domainerrors.ErrForbidden
	}

	isRegistered := user.Status != entity.UserStatusPending
	if isRegistered {
		user.Activate()
		if uerr := uc.userRepo.Update(ctx, user); uerr != nil {
			return nil, uerr
		}
	}

	tp, err := uc.issueTokens(user)
	if err != nil {
		return nil, err
	}
	tp.IsRegistered = isRegistered
	return tp, nil
}

// otpVerified проверяет, что для номера недавно был успешно подтверждён OTP.
// Защищает регистрацию: нельзя зарегистрировать номер без подтверждения владения.
func (uc *authUseCase) otpVerified(ctx context.Context, phone string) bool {
	// Телефон, подтверждённый через Telegram (контакт у бота), не требует OTP:
	// Telegram уже гарантировал владение номером.
	if uc.telegramRepo != nil && uc.telegramRepo.HasContactByPhone(ctx, phone) {
		return true
	}
	o, err := uc.otpRepo.GetLatestByPhone(ctx, phone)
	if err != nil {
		return false
	}
	return o.IsUsed && time.Since(o.CreatedAt) < 15*time.Minute
}

func (uc *authUseCase) RegisterCustomer(ctx context.Context, in RegisterCustomerInput) (*entity.User, error) {
	if !uc.otpVerified(ctx, in.Phone) {
		return nil, domainerrors.ErrUnauthorized
	}
	existing, gerr := uc.userRepo.GetByPhoneAndRole(ctx, in.Phone, entity.RoleCustomer)
	if gerr == nil && existing.Status == entity.UserStatusPending {
		existing.FullName = in.FullName
		existing.Role = entity.RoleCustomer
		existing.UserType = in.UserType
		existing.Region = in.Region
		existing.CompanyName = in.CompanyName
		existing.Status = entity.UserStatusActive
		if uerr := uc.userRepo.Update(ctx, existing); uerr != nil {
			return nil, fmt.Errorf("RegisterCustomer update: %w", uerr)
		}
		return existing, nil
	} else if gerr == nil {
		return nil, domainerrors.ErrAlreadyExists
	}

	user := entity.NewUser(in.Phone, in.FullName, entity.RoleCustomer, in.UserType, in.Region)
	user.CompanyName = in.CompanyName

	if err := uc.userRepo.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("RegisterCustomer: %w", err)
	}
	return user, nil
}

func (uc *authUseCase) RegisterDriver(ctx context.Context, in RegisterDriverInput) (*entity.User, error) {
	if !uc.otpVerified(ctx, in.Phone) {
		return nil, domainerrors.ErrUnauthorized
	}
	existing, gerr := uc.userRepo.GetByPhoneAndRole(ctx, in.Phone, entity.RoleDriver)
	var user *entity.User
	if gerr == nil && existing.Status == entity.UserStatusPending {
		existing.FullName = in.FullName
		existing.Role = entity.RoleDriver
		existing.UserType = entity.UserTypeIndividual
		existing.Region = in.Region
		existing.Status = entity.UserStatusActive
		if uerr := uc.userRepo.Update(ctx, existing); uerr != nil {
			return nil, uerr
		}
		user = existing
	} else if gerr == nil {
		return nil, domainerrors.ErrAlreadyExists
	} else {
		user = entity.NewUser(in.Phone, in.FullName, entity.RoleDriver, entity.UserTypeIndividual, in.Region)
		if err := uc.userRepo.Create(ctx, user); err != nil {
			return nil, err
		}
	}

	profile := entity.NewDriverProfile(user.ID, in.LicenseNo)
	if err := uc.driverRepo.Create(ctx, profile); err != nil {
		return nil, err
	}

	// Если машина с таким номером уже есть (владелец автопарка добавил её
	// без водителя) — привязываем водителя к ней вместо создания дубля.
	if existing, e := uc.vehicleRepo.GetByPlate(ctx, in.PlateNumber); e == nil && existing != nil {
		did := profile.ID
		existing.DriverID = &did
		existing.Model = in.Model
		existing.Type = in.VehicleType
		existing.CapacityKg = in.CapacityKg
		existing.VolumeM3 = in.VolumeM3
		if err := uc.vehicleRepo.Update(ctx, existing); err != nil {
			return nil, err
		}
		return user, nil
	}

	vehicle := entity.NewVehicle(profile.ID, in.PlateNumber, in.Model, in.VehicleType, in.CapacityKg, in.VolumeM3)
	if err := uc.vehicleRepo.Create(ctx, vehicle); err != nil {
		return nil, err
	}

	return user, nil
}

func (uc *authUseCase) RegisterFleetOwner(ctx context.Context, in RegisterFleetOwnerInput) (*entity.User, error) {
	if !uc.otpVerified(ctx, in.Phone) {
		return nil, domainerrors.ErrUnauthorized
	}
	companyName := in.CompanyName
	existing, gerr := uc.userRepo.GetByPhoneAndRole(ctx, in.Phone, entity.RoleFleetOwner)
	if gerr == nil && existing.Status == entity.UserStatusPending {
		existing.FullName = in.FullName
		existing.Role = entity.RoleFleetOwner
		existing.UserType = entity.UserTypeLegal
		existing.Region = in.Region
		existing.CompanyName = &companyName
		existing.Status = entity.UserStatusActive
		if uerr := uc.userRepo.Update(ctx, existing); uerr != nil {
			return nil, uerr
		}
		fleet := entity.NewFleet(existing.ID, in.CompanyName, "")
		if ferr := uc.fleetRepo.Create(ctx, fleet); ferr != nil {
			return nil, ferr
		}
		return existing, nil
	} else if gerr == nil {
		return nil, domainerrors.ErrAlreadyExists
	}

	user := entity.NewUser(in.Phone, in.FullName, entity.RoleFleetOwner, entity.UserTypeLegal, in.Region)
	user.CompanyName = &companyName

	if err := uc.userRepo.Create(ctx, user); err != nil {
		return nil, err
	}

	fleet := entity.NewFleet(user.ID, in.CompanyName, "")
	if err := uc.fleetRepo.Create(ctx, fleet); err != nil {
		return nil, err
	}

	return user, nil
}

// sessionKeep – сколько помним вход водителя и заказчика с последнего продления.
const sessionKeep = 365 * 24 * time.Hour

func (uc *authUseCase) RefreshToken(ctx context.Context, refreshToken string) (*TokenPair, error) {
	claims, err := uc.jwtSvc.ParseRefresh(refreshToken, sessionKeep)
	if err != nil {
		return nil, domainerrors.ErrUnauthorized
	}
	// В панель сотрудник входит заново, как только срок вышел.
	if claims.Role == entity.RoleAdmin && (claims.ExpiresAt == nil || claims.ExpiresAt.Before(time.Now())) {
		return nil, domainerrors.ErrUnauthorized
	}

	user, err := uc.userRepo.GetByID(ctx, claims.UserID)
	if err != nil {
		return nil, domainerrors.ErrUnauthorized
	}

	if !user.IsActive() {
		return nil, domainerrors.ErrForbidden
	}

	return uc.issueTokens(user)
}

func (uc *authUseCase) GetUserByID(ctx context.Context, id uuid.UUID) (*entity.User, error) {
	return uc.userRepo.GetByID(ctx, id)
}

func (uc *authUseCase) RefreshInviteCode(ctx context.Context, id uuid.UUID) (string, error) {
	u, err := uc.userRepo.GetByID(ctx, id)
	if err != nil {
		return "", err
	}
	u.InviteCode = entity.GenerateInviteCode()
	if err := uc.userRepo.Update(ctx, u); err != nil {
		return "", err
	}
	return u.InviteCode, nil
}

func (uc *authUseCase) UpdateProfile(ctx context.Context, id uuid.UUID, fullName string, companyName *string, region, phone string) (*entity.User, error) {
	u, err := uc.userRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	// Смена телефона — с проверкой уникальности.
	if phone != "" && phone != u.Phone {
		if existing, perr := uc.userRepo.GetByPhoneAndRole(ctx, phone, u.Role); perr == nil && existing != nil && existing.ID != id {
			return nil, domainerrors.ErrAlreadyExists
		}
		u.Phone = phone
	}
	if fullName != "" {
		u.FullName = fullName
	}
	u.CompanyName = companyName
	if region != "" {
		u.Region = region
	}
	if err := uc.userRepo.Update(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

func (uc *authUseCase) IssueTokens(ctx context.Context, user *entity.User) (*TokenPair, error) {
	return uc.issueTokens(user)
}

func (uc *authUseCase) issueTokens(user *entity.User) (*TokenPair, error) {
	access, err := uc.jwtSvc.Generate(user.ID, user.Role, uc.accessTTL)
	if err != nil {
		return nil, err
	}
	refresh, err := uc.jwtSvc.Generate(user.ID, user.Role, uc.refreshTTL)
	if err != nil {
		return nil, err
	}
	return &TokenPair{AccessToken: access, RefreshToken: refresh}, nil
}

// ErrContactNotShared — пользователь ещё не поделился номером с ботом.
var ErrContactNotShared = fmt.Errorf("telegram contact not shared")

// TelegramAuth — вход через Telegram Mini App: телефон берётся из контакта,
// которым пользователь поделился с ботом. SMS не требуется.
func (uc *authUseCase) TelegramAuth(ctx context.Context, telegramID int64, role entity.Role) (*TokenPair, error) {
	// В панель через Telegram не входят: пароль здесь никто не спрашивает.
	if role == entity.RoleAdmin {
		return nil, domainerrors.ErrForbidden
	}
	phone, err := uc.telegramRepo.GetPhoneByTelegramID(ctx, telegramID)
	if err != nil || phone == "" {
		return nil, ErrContactNotShared
	}
	if role == "" {
		role = entity.RoleCustomer
	}
	user, err := uc.userRepo.GetByPhoneAndRole(ctx, phone, role)
	if err != nil {
		if createErr := uc.createPendingUser(ctx, phone, role); createErr != nil {
			return nil, createErr
		}
		user, err = uc.userRepo.GetByPhoneAndRole(ctx, phone, role)
		if err != nil {
			return nil, err
		}
	}
	_ = uc.telegramRepo.SetUserTelegramID(ctx, user.ID, telegramID)
	return uc.issueTokens(user)
}

// DeleteAccount удаляет аккаунт по требованию пользователя: стирает личные
// данные и закрывает вход. История заказов остаётся у второй стороны сделки,
// но уже обезличенной — об этом сказано в политике конфиденциальности.
func (uc *authUseCase) DeleteAccount(ctx context.Context, id uuid.UUID) error {
	return uc.userRepo.DeleteAccount(ctx, id)
}

// RequestDeletion принимает заявку с сайта от человека, у которого приложение
// уже удалено: проверить его по OTP мы не можем, поэтому заявку обрабатывают
// вручную через админку.
func (uc *authUseCase) RequestDeletion(ctx context.Context, phone, note string) error {
	return uc.userRepo.CreateDeletionRequest(ctx, phone, note)
}
