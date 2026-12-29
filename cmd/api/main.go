package main

import (
	"context"
	"strings"

	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/truck-delivery/platform/config"
	deliveryHTTP "github.com/truck-delivery/platform/internal/delivery/http"
	"github.com/truck-delivery/platform/internal/delivery/http/handler"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/internal/domain/repository"
	"github.com/truck-delivery/platform/internal/repository/postgres"
	adminUC "github.com/truck-delivery/platform/internal/usecase/admin"
	authUC "github.com/truck-delivery/platform/internal/usecase/auth"
	boardUC "github.com/truck-delivery/platform/internal/usecase/board"
	broadcastUC "github.com/truck-delivery/platform/internal/usecase/broadcast"
	cleanupUC "github.com/truck-delivery/platform/internal/usecase/cleanup"
	engageUC "github.com/truck-delivery/platform/internal/usecase/engage"
	fleetUC "github.com/truck-delivery/platform/internal/usecase/fleet"
	notifUC "github.com/truck-delivery/platform/internal/usecase/notification"
	orderUC "github.com/truck-delivery/platform/internal/usecase/order"
	ratingUC "github.com/truck-delivery/platform/internal/usecase/rating"
	tariffUC "github.com/truck-delivery/platform/internal/usecase/tariff"
	"github.com/truck-delivery/platform/internal/usecase/tgbridge"
	vehicleUC "github.com/truck-delivery/platform/internal/usecase/vehicle"
	wakeUC "github.com/truck-delivery/platform/internal/usecase/wake"
	watchUC "github.com/truck-delivery/platform/internal/usecase/watch"
	"github.com/truck-delivery/platform/pkg/fcm"
	"github.com/truck-delivery/platform/pkg/jwt"
	"github.com/truck-delivery/platform/pkg/logger"
	"github.com/truck-delivery/platform/pkg/otp"
	"github.com/truck-delivery/platform/pkg/sms"
	"github.com/truck-delivery/platform/pkg/tgbot"
	"github.com/truck-delivery/platform/webapp"
	"go.uber.org/zap"
)

func main() {
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}

	// JWT-секрет обязателен и должен быть достаточно длинным.
	if len(cfg.JWT.Secret) < 32 {
		fmt.Fprintln(os.Stderr, "FATAL: JWT_SECRET must be set and at least 32 characters")
		os.Exit(1)
	}

	if err := logger.Init(cfg.App.Env); err != nil {
		fmt.Fprintf(os.Stderr, "logger: %v\n", err)
	}
	defer logger.Sync()

	dbCtx, dbCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer dbCancel()

	db, err := postgres.New(dbCtx, cfg.Postgres.DSN())
	if err != nil {
		fmt.Fprintf(os.Stderr, "db: %v\n", err)
		os.Exit(1)
	}
	defer db.Pool.Close()

	userRepo := postgres.NewUserRepo(db)
	telegramRepo := postgres.NewTelegramRepo(db)
	orderRepo := postgres.NewOrderRepo(db)
	driverRepo := postgres.NewDriverRepo(db)
	vehicleRepo := postgres.NewVehicleRepo(db)
	otpRepo := postgres.NewOTPRepo(db)
	geoRepo := postgres.NewGeoRepo(db)
	ratingRepo := postgres.NewRatingRepo(db)
	tariffRepo := postgres.NewTariffRepo(db)
	fleetRepo := postgres.NewFleetRepo(db)
	docRepo := postgres.NewDocumentRepo(db)
	supportRepo := postgres.NewSupportRepo(db)
	boardRepo := postgres.NewBoardRepo(db)

	jwtSvc := jwt.NewService(cfg.JWT.Secret)

	// Отправка кодов входа. На бою — Eskiz; заглушка печатает код в лог,
	// и это нормально только при разработке. Если на боевом сервере остаётся
	// заглушка, пишем об этом в лог громко: вход по коду из логов — дыра.
	// Eskiz включается сам, если заданы логин и пароль, — отдельный флаг
	// SMS_PROVIDER=eskiz больше не обязателен (его легко забыть).
	var smsSender sms.Sender
	provider := strings.ToLower(strings.TrimSpace(cfg.SMS.Provider))
	hasEskiz := cfg.SMS.Email != "" && cfg.SMS.Password != ""
	switch {
	case provider == "off" || provider == "disabled":
		// SMS выключены намеренно (например, пока Eskiz не одобрил текст):
		// код приходит только в Telegram, приложение ведёт человека в бота.
		smsSender = sms.NewDisabledSender()
		logger.L().Warn("SMS: выключены настройкой SMS_PROVIDER=" + provider + " — код приходит только в Telegram")
	case provider == "eskiz" || (provider == "" && hasEskiz):
		eskiz := sms.NewEskizSender(cfg.SMS.Email, cfg.SMS.Password, os.Getenv("ESKIZ_FROM"))
		smsSender = eskiz
		logger.L().Info("SMS: Eskiz подключён")
		// Проверяем логин и пароль сразу: о неверных данных лучше узнать из
		// лога при деплое, чем от человека, которому не пришёл код.
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := eskiz.Check(ctx); err != nil {
				logger.L().Error("SMS: Eskiz не пускает — проверьте SMS_EMAIL и SMS_PASSWORD: " + err.Error())
				return
			}
			logger.L().Info("SMS: вход в Eskiz проверен")
		}()
		if t := os.Getenv("SMS_OTP_TEXT"); t != "" && !strings.Contains(t, "{code}") {
			logger.L().Error("SMS_OTP_TEXT без {code} — будет отправляться текст по умолчанию")
		}
	case cfg.App.Env == "production":
		// Заглушка на бою печатала бы коды в лог — это дыра — и отвечала бы
		// "отправлено", хотя SMS никто не получит. Лучше честный отказ:
		// приложение предложит войти через Telegram-бота.
		smsSender = sms.NewDisabledSender()
		logger.L().Warn("SMS: Eskiz не настроен — вход по SMS выключен, работает только код в Telegram. " +
			"Задайте SMS_EMAIL и SMS_PASSWORD")
	default:
		smsSender = sms.NewStubSender()
	}
	if n := len(otp.LoadReviewLogins()); n > 0 {
		logger.L().Info(fmt.Sprintf("вход для проверяющих магазинов включён: номеров %d", n))
	}
	fcmSender := fcm.New()

	authUseCase := authUC.New(userRepo, driverRepo, vehicleRepo, otpRepo, fleetRepo, jwtSvc, smsSender, telegramRepo,
		cfg.JWT.AccessTTL, cfg.JWT.RefreshTTL)
	tariffUseCase := tariffUC.New(tariffRepo)
	orderUseCase := orderUC.NewWithPricer(orderRepo, driverRepo, tariffUseCase)
	if v, ok := orderUseCase.(interface {
		SetVehicleRepo(repository.VehicleRepository)
	}); ok {
		v.SetVehicleRepo(vehicleRepo) // бронь проверяет грузоподъёмность и спецкузов
	}
	ratingUseCase := ratingUC.New(ratingRepo, orderRepo)
	fleetUseCase := fleetUC.New(fleetRepo, driverRepo, geoRepo, userRepo, vehicleRepo)
	boardUseCase := boardUC.New(boardRepo)
	adminUseCase := adminUC.New(userRepo, orderRepo)
	tgBot := tgbot.New(os.Getenv("TELEGRAM_BOT_TOKEN"), os.Getenv("TG_WEBAPP_URL"), logger.L())
	notifUseCase := notifUC.New(userRepo, fcmSender, telegramRepo, tgBot)
	notifRepo := postgres.NewNotificationRepo(db)
	notifUseCase.SetStore(notifRepo)
	// Коды входа уходят в Telegram тем, кто делился номером с ботом.
	authUseCase.SetTelegramSender(tgBot)

	authHandler := handler.NewAuthHandler(authUseCase, os.Getenv("TELEGRAM_BOT_TOKEN")).
		SetBotUsername(os.Getenv("TELEGRAM_BOT_USERNAME"))
	engageService := engageUC.New(postgres.NewEngageRepo(db), userRepo, driverRepo, fleetRepo, vehicleRepo, ratingRepo, notifUseCase)
	orderHandler := handler.NewOrderHandlerWithDriver(orderUseCase, driverRepo, userRepo, vehicleRepo, ratingRepo, notifUseCase).
		SetEngage(engageService)
	engageHandler := handler.NewEngageHandler(engageService, orderUseCase, driverRepo)
	ratingHandler := handler.NewRatingHandler(ratingUseCase, driverRepo)
	geoHandler := handler.NewGeoHandlerWithDriver(geoRepo, driverRepo, orderRepo)
	fleetHandler := handler.NewFleetHandlerFull(fleetUseCase, orderRepo, userRepo, driverRepo, vehicleRepo, ratingRepo, notifUseCase)
	driverStatsHandler := handler.NewDriverStatsHandler(orderRepo, driverRepo, ratingRepo, userRepo, fleetRepo)
	tariffHandler := handler.NewTariffHandler(tariffUseCase)
	adminHandler := handler.NewAdminHandler(adminUseCase)
	exportHandler := handler.NewExportHandler(adminUseCase, boardUseCase, userRepo, driverRepo)
	deletionHandler := handler.NewDeletionHandler(userRepo)
	swaggerHandler := handler.NewSwaggerHandler()
	fcmHandler := handler.NewFCMHandler(userRepo, fcmSender)
	documentHandler := handler.NewDocumentHandler(docRepo, driverRepo)
	supportHandler := handler.NewSupportHandler(supportRepo, userRepo).SetNotifier(notifUseCase)
	boardHandler := handler.NewBoardHandler(boardUseCase, tariffUseCase)
	nearbyHandler := handler.NewNearbyHandler(geoRepo, fcmSender)
	releaseRepo := postgres.NewAppReleaseRepo(db)
	releaseHandler := handler.NewAppReleaseHandler(releaseRepo)

	// Список машин ведут в админке. Не прочитали — работаем с исходным.
	vehicleSvc := vehicleUC.New(postgres.NewVehicleTypeRepo(db))
	vehicleErr := func(err error) { logger.L().Error("список машин не прочитан", zap.Error(err)) }
	if err := vehicleSvc.Load(context.Background()); err != nil {
		vehicleErr(err)
	}

	overviewRepo := postgres.NewOverviewRepo(db)
	exportHandler.SetTelegram(overviewRepo, tgBot)
	authHandler.SetStaffLogin(overviewRepo).SetTelegramNames(telegramRepo).SetTelegramStaff(overviewRepo)
	router := deliveryHTTP.NewRouter(
		jwtSvc,
		authHandler, orderHandler, ratingHandler, geoHandler,
		fleetHandler, driverStatsHandler, tariffHandler, adminHandler, exportHandler, deletionHandler,
		swaggerHandler, fcmHandler,
		documentHandler, supportHandler, boardHandler, nearbyHandler, releaseHandler,
		func(id uuid.UUID, visit entity.Visit) {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = userRepo.TouchLastSeen(ctx, id, visit)
		},
	).SetEngage(engageHandler).SetNotifications(handler.NewNotificationHandler(notifRepo)).SetAnalytics(handler.NewAnalyticsHandler(postgres.NewAnalyticsRepo(db))).
		SetOverview(handler.NewOverviewHandler(overviewRepo)).SetPanelGuards(overviewRepo, overviewRepo).
		SetCalls(handler.NewCallHandler(overviewRepo)).SetVehicleTypes(handler.NewVehicleTypeHandler(vehicleSvc)).
		SetAdMessage(handler.NewAdMessageHandler(overviewRepo, os.Getenv("TELEGRAM_BOT_USERNAME"))).
		SetTrucks(handler.NewTruckHandler(boardUseCase, overviewRepo)).
		SetAppFiles(handler.NewAppFileHandler(os.Getenv("APP_FILES_DIR"), releaseRepo)).
		SetBroadcasts(handler.NewBroadcastHandler(postgres.NewBroadcastRepo(db)))

	port := cfg.App.Port
	if port == 0 {
		port = 8080
	}

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", port),
		Handler:      engineWithWebapp(router, jwtSvc, telegramRepo, tgBot),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Фоновая уборка устаревших данных (треки, просроченные OTP).
	cleanupCtx, cleanupCancel := context.WithCancel(context.Background())
	defer cleanupCancel()
	cleanupUC.New(geoRepo, otpRepo, boardRepo, logger.L()).Start(cleanupCtx)

	// Утренняя сводка: «по вашим маршрутам N новых грузов» в 08:00 по Ташкенту.
	engageService.StartDigest(cleanupCtx, logger.L())
	// BOARD_ALERTS_TICK_SEC — только для проверок: на бою доска проверяется раз в 2 минуты.
	boardTick := time.Duration(0)
	if v, err := strconv.Atoi(os.Getenv("BOARD_ALERTS_TICK_SEC")); err == nil && v > 0 {
		boardTick = time.Duration(v) * time.Second
	}
	// Маршрут и кузов в новых объявлениях сверяем с текстом – до рассылки водителям.
	refiner := boardUC.NewRefiner(boardRepo, func(err error) { logger.Error("проверка объявлений", zap.Error(err)) })
	refiner.Start(cleanupCtx, func(n int) {
		logger.Info("разбор объявлений исправлен", zap.Int("штук", n))
	})
	engageService.BeforeBoard = func(ctx context.Context) { refiner.Run(ctx) }
	engageService.StartBoardAlerts(cleanupCtx, logger.L(), boardTick)
	// Брони с подтверждением: заказчик не ответил за 15 минут.
	resTick := 30 * time.Second
	if v, err := strconv.Atoi(os.Getenv("RESERVATION_TICK_SEC")); err == nil && v > 0 {
		resTick = time.Duration(v) * time.Second
	}
	orderUC.StartReservationWorker(cleanupCtx, orderUseCase, notifUseCase, logger.L(), resTick)
	// Старые заявки: бот спрашивает, нужны ли ещё, и без ответа закрывает. Срок – в панели.
	staleTick := time.Hour
	if v, err := strconv.Atoi(os.Getenv("STALE_TICK_SEC")); err == nil && v > 0 {
		staleTick = time.Duration(v) * time.Second
	}
	stale := orderUC.NewStale(orderUseCase, overviewRepo, notifUseCase, telegramRepo, logger.L())
	stale.Start(cleanupCtx, staleTick)
	orderHandler.SetStillKeeper(stale)
	tgBot.OnChoice = stale.Answer
	// Объявления перестали приходить – владелец узнаёт от бота.
	if tgBot.Enabled() {
		watchUC.StartAds(cleanupCtx, overviewRepo, tgBot, logger.L(), 0)
	}

	// Воркер пробуждения: будит водителей, чьё приложение замолчало в фоне.
	broadcastRepo := postgres.NewBroadcastRepo(db)
	waker := wakeUC.New(geoRepo, fcmSender, logger.L())
	waker.Forget = broadcastRepo.ForgetToken
	waker.Start(cleanupCtx)

	// Рассылка водителям о новых грузах: по расписанию из панели.
	broadcastTick, _ := strconv.Atoi(os.Getenv("BROADCAST_TICK_SEC"))
	broadcastUC.New(broadcastRepo, fcmSender, tgBot, overviewRepo, logger.L()).Start(cleanupCtx, time.Duration(broadcastTick)*time.Second)

	// Telegram-бот: контакты для входа + Live Location водителей + уведомления.
	tgBridge := tgbridge.New(telegramRepo, driverRepo, orderRepo, geoRepo, logger.L())
	tgBot.OnContact = func(ctx context.Context, tgID int64, phone string) string {
		_ = telegramRepo.UpsertContact(ctx, tgID, phone)
		// Если приложение ждёт вход по этому номеру (SMS не ушло) — бот сразу присылает код.
		return authUseCase.TelegramContact(ctx, tgID, phone)
	}
	tgBot.OnStart = authUseCase.TelegramStart
	tgBot.OnLocation = tgBridge.HandleLocation
	// /admin: панель открывается прямо в боте, но только тем, кто привязан к команде.
	tgBot.OnAdmin = func(ctx context.Context, tgID int64) bool {
		staff, err := overviewRepo.StaffByTelegram(ctx, tgID)
		return err == nil && staff != nil
	}
	tgBot.OnUser = func(ctx context.Context, tgID int64, username string) {
		_ = telegramRepo.SaveUsername(ctx, tgID, username)
	}
	tgBot.Start(cleanupCtx)
	go vehicleSvc.Watch(cleanupCtx, vehicleErr)
	// Ники тех, кто поделился номером раньше, узнаём у Telegram в фоне.
	tgBot.StartUsernameSync(cleanupCtx, telegramRepo)

	go func() {
		fmt.Printf("🚛 Truck Delivery API on :%d\n", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "server: %v\n", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}

// engineWithWebapp дорегистрирует встроенный Telegram Mini App поверх основного роутера.
func engineWithWebapp(r *deliveryHTTP.Router, jwtSvc *jwt.Service,
	tgRepo *postgres.TelegramRepo, bot *tgbot.Bot) *gin.Engine {
	e := r.Setup()
	webapp.Register(e, os.Getenv("TELEGRAM_BOT_USERNAME"))
	// Кнопка «фоновая трансляция» в мини-аппе: бот присылает пошаговую подсказку в чат.
	e.POST("/api/v1/telegram/live-hint", middleware.Auth(jwtSvc), func(c *gin.Context) {
		uid := middleware.MustUserID(c)
		tgID, ok := tgRepo.GetTelegramIDByUserID(c.Request.Context(), uid)
		if ok && bot.Enabled() {
			go bot.SendMessage(context.Background(), tgID,
				"📍 Фоновая трансляция геопозиции\n\n"+
					"Чтобы заказчик видел вас при закрытой мини-аппе:\n"+
					"1) Нажмите 📎 (скрепку) внизу\n"+
					"2) Выберите «Геопозиция»\n"+
					"3) «Транслировать геопозицию» → 8 часов\n"+
					"4) Отправить\n\n"+
					"Когда завершите рейс — остановите трансляцию.")
		}
		c.JSON(200, gin.H{"data": gin.H{"sent": ok}})
	})
	return e
}
