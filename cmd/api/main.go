// @title           Truck Delivery Platform API
// @version         1.0
// @description     REST API для платформы грузовых перевозок (Республика Узбекистан)
// @termsOfService  http://swagger.io/terms/

// @contact.name   Truck Delivery Support
// @contact.email  support@truckdelivery.uz

// @license.name  MIT

// @host      localhost:8080
// @BasePath  /

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Формат: Bearer <access_token>

package main

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/truck-delivery/platform/config"
	deliveryHTTP "github.com/truck-delivery/platform/internal/delivery/http"
	"github.com/truck-delivery/platform/internal/delivery/http/handler"
	"github.com/truck-delivery/platform/internal/repository/postgres"
	"github.com/truck-delivery/platform/internal/worker"
	adminUC "github.com/truck-delivery/platform/internal/usecase/admin"
	assignmentUC "github.com/truck-delivery/platform/internal/usecase/assignment"
	authUC "github.com/truck-delivery/platform/internal/usecase/auth"
	fleetUC "github.com/truck-delivery/platform/internal/usecase/fleet"
	orderUC "github.com/truck-delivery/platform/internal/usecase/order"
	ratingUC "github.com/truck-delivery/platform/internal/usecase/rating"
	tariffUC "github.com/truck-delivery/platform/internal/usecase/tariff"
	"github.com/truck-delivery/platform/pkg/jwt"
	"github.com/truck-delivery/platform/pkg/logger"
	"github.com/truck-delivery/platform/pkg/sms"
	"go.uber.org/zap"
)

func main() {
	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = resolveConfigPath()
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		panic("load config: " + err.Error())
	}

	if err := logger.Init(cfg.App.Env); err != nil {
		panic("init logger: " + err.Error())
	}
	defer logger.Sync()

	dbCtx, dbCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer dbCancel()

	db, err := postgres.New(dbCtx, cfg.Postgres.DSN())
	if err != nil {
		logger.Fatal("connect postgres", zap.Error(err))
	}
	defer db.Close()
	logger.Info("postgres connected")

	userRepo       := postgres.NewUserRepo(db)
	driverRepo     := postgres.NewDriverRepo(db)
	vehicleRepo    := postgres.NewVehicleRepo(db)
	fleetRepo      := postgres.NewFleetRepo(db)
	orderRepo      := postgres.NewOrderRepo(db)
	assignmentRepo := postgres.NewAssignmentRepo(db)
	geoRepo        := postgres.NewGeoRepo(db)
	otpRepo        := postgres.NewOTPRepo(db)
	ratingRepo     := postgres.NewRatingRepo(db)
	tariffRepo     := postgres.NewTariffRepo(db)

	jwtSvc := jwt.NewService(cfg.JWT.Secret)

	var smsSender sms.Sender
	switch cfg.SMS.Provider {
	case "eskiz":
		smsSender = sms.NewEskizSender(cfg.SMS.Email, cfg.SMS.Password)
	case "telegram":
		smsSender = sms.NewTelegramSender(cfg.SMS.TelegramBotToken)
	case "telegram_mtproto":
		smsSender = sms.NewTelegramMTProtoSender(
			cfg.SMS.TelegramAPIID,
			cfg.SMS.TelegramAPIHash,
			cfg.SMS.TelegramSenderPhone,
			cfg.SMS.TelegramPassword2FA,
		)
	default:
		smsSender = sms.NewStubSender()
		logger.Info("using stub SMS sender")
	}

	authUseCase   := authUC.New(userRepo, driverRepo, vehicleRepo, otpRepo, fleetRepo, jwtSvc, smsSender)
	orderUseCase  := orderUC.NewWithDriver(orderRepo, driverRepo)
	assignUseCase := assignmentUC.New(orderRepo, assignmentRepo, driverRepo)
	ratingUseCase := ratingUC.New(ratingRepo, orderRepo)
	fleetUseCase  := fleetUC.New(fleetRepo, driverRepo, geoRepo, userRepo)
	tariffUseCase := tariffUC.New(tariffRepo)
	adminUseCase  := adminUC.New(userRepo, orderRepo)

	authHandler   := handler.NewAuthHandler(authUseCase)
	orderHandler  := handler.NewOrderHandlerWithDriver(orderUseCase, assignUseCase, driverRepo)
	ratingHandler := handler.NewRatingHandler(ratingUseCase)
	geoHandler    := handler.NewGeoHandler(geoRepo)
	fleetHandler  := handler.NewFleetHandler(fleetUseCase)
	tariffHandler := handler.NewTariffHandler(tariffUseCase)
	adminHandler  := handler.NewAdminHandler(adminUseCase)
	swaggerHandler := handler.NewSwaggerHandler()

	router := deliveryHTTP.NewRouter(
		jwtSvc,
		authHandler, orderHandler, ratingHandler, geoHandler,
		fleetHandler, tariffHandler, adminHandler,
		swaggerHandler,
	)
	server := deliveryHTTP.NewServer(cfg.App.Port, router)

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	go worker.NewAssignmentWorker(assignUseCase).Run(workerCtx)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		if err := server.Run(); err != nil {
			logger.Fatal("server error", zap.Error(err))
		}
	}()

	<-quit
	logger.Info("shutting down...")
	workerCancel()
	server.Shutdown()
}

func resolveConfigPath() string {
	candidates := []string{"config/config.yaml"}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "config", "config.yaml"),
			filepath.Join(exeDir, "..", "config", "config.yaml"),
		)
	}
	_, filename, _, ok := runtime.Caller(0)
	if ok {
		srcRoot := filepath.Join(filepath.Dir(filename), "..", "..")
		candidates = append(candidates, filepath.Join(srcRoot, "config", "config.yaml"))
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return "config/config.yaml"
}
