package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/truck-delivery/platform/config"
	deliveryHTTP "github.com/truck-delivery/platform/internal/delivery/http"
	"github.com/truck-delivery/platform/internal/delivery/http/handler"
	"github.com/truck-delivery/platform/internal/repository/postgres"
	adminUC "github.com/truck-delivery/platform/internal/usecase/admin"
	assignmentUC "github.com/truck-delivery/platform/internal/usecase/assignment"
	authUC "github.com/truck-delivery/platform/internal/usecase/auth"
	fleetUC "github.com/truck-delivery/platform/internal/usecase/fleet"
	notifUC "github.com/truck-delivery/platform/internal/usecase/notification"
	orderUC "github.com/truck-delivery/platform/internal/usecase/order"
	ratingUC "github.com/truck-delivery/platform/internal/usecase/rating"
	tariffUC "github.com/truck-delivery/platform/internal/usecase/tariff"
	"github.com/truck-delivery/platform/pkg/fcm"
	"github.com/truck-delivery/platform/pkg/jwt"
	"github.com/truck-delivery/platform/pkg/sms"
)

func main() {
	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = "config.yaml"
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		cfg = &config.Config{
			App:      config.AppConfig{Env: getEnv("APP_ENV", "production"), Port: 8080},
			Postgres: config.PostgresConfig{
				Host: getEnv("POSTGRES_HOST", "localhost"), Port: 5432,
				User: getEnv("POSTGRES_USER", "truck"), Password: getEnv("POSTGRES_PASSWORD", ""),
				DBName: getEnv("POSTGRES_DB", "truck_delivery"), SSLMode: getEnv("POSTGRES_SSLMODE", "disable"),
			},
			JWT: config.JWTConfig{Secret: getEnv("JWT_SECRET", "dev-secret")},
		}
	}

	dbCtx, dbCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer dbCancel()

	db, err := postgres.New(dbCtx, cfg.Postgres.DSN())
	if err != nil {
		fmt.Fprintf(os.Stderr, "db: %v\n", err)
		os.Exit(1)
	}
	defer db.Pool.Close()

	userRepo       := postgres.NewUserRepo(db)
	orderRepo      := postgres.NewOrderRepo(db)
	driverRepo     := postgres.NewDriverRepo(db)
	vehicleRepo    := postgres.NewVehicleRepo(db)
	assignmentRepo := postgres.NewAssignmentRepo(db)
	otpRepo        := postgres.NewOTPRepo(db)
	geoRepo        := postgres.NewGeoRepo(db)
	ratingRepo     := postgres.NewRatingRepo(db)
	tariffRepo     := postgres.NewTariffRepo(db)
	fleetRepo      := postgres.NewFleetRepo(db)

	jwtSvc    := jwt.NewService(cfg.JWT.Secret)
	smsSender := sms.NewStubSender()
	fcmSender := fcm.New()

	authUseCase   := authUC.New(userRepo, driverRepo, vehicleRepo, otpRepo, fleetRepo, jwtSvc, smsSender)
	orderUseCase  := orderUC.NewWithDriver(orderRepo, driverRepo)
	assignUseCase := assignmentUC.New(orderRepo, assignmentRepo, driverRepo)
	ratingUseCase := ratingUC.New(ratingRepo, orderRepo)
	fleetUseCase  := fleetUC.New(fleetRepo, driverRepo, geoRepo, userRepo)
	tariffUseCase := tariffUC.New(tariffRepo)
	adminUseCase  := adminUC.New(userRepo, orderRepo)
	notifUseCase  := notifUC.New(userRepo, fcmSender)

	authHandler    := handler.NewAuthHandler(authUseCase)
	orderHandler   := handler.NewOrderHandlerWithDriver(orderUseCase, assignUseCase, driverRepo, notifUseCase)
	ratingHandler  := handler.NewRatingHandler(ratingUseCase)
	geoHandler     := handler.NewGeoHandlerWithDriver(geoRepo, driverRepo)
<<<<<<< HEAD
	fleetHandler   := handler.NewFleetHandlerWithOrders(fleetUseCase, orderRepo)
	driverStatsHandler := handler.NewDriverStatsHandler(orderRepo, driverRepo, ratingRepo)
=======
	fleetHandler   := handler.NewFleetHandler(fleetUseCase)
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
	tariffHandler  := handler.NewTariffHandler(tariffUseCase)
	adminHandler   := handler.NewAdminHandler(adminUseCase)
	swaggerHandler := handler.NewSwaggerHandler()
	fcmHandler     := handler.NewFCMHandler(userRepo, fcmSender)

	router := deliveryHTTP.NewRouter(
		jwtSvc,
		authHandler, orderHandler, ratingHandler, geoHandler,
<<<<<<< HEAD
		fleetHandler, driverStatsHandler, tariffHandler, adminHandler,
=======
		fleetHandler, tariffHandler, adminHandler,
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
		swaggerHandler, fcmHandler,
	)

	port := cfg.App.Port
	if port == 0 { port = 8080 }

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", port),
		Handler:      router.Setup(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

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

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" { return v }
	return def
<<<<<<< HEAD
}
=======
}
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
