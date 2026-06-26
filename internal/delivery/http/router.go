package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/handler"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/jwt"
)

type Router struct {
	engine         *gin.Engine
	jwtSvc         *jwt.Service
	authHandler    *handler.AuthHandler
	orderHandler   *handler.OrderHandler
	ratingHandler  *handler.RatingHandler
	geoHandler     *handler.GeoHandler
	fleetHandler   *handler.FleetHandler
<<<<<<< HEAD
	driverStatsHandler *handler.DriverStatsHandler
=======
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
	tariffHandler  *handler.TariffHandler
	adminHandler   *handler.AdminHandler
	swaggerHandler *handler.SwaggerHandler
	fcmHandler     *handler.FCMHandler
}

func NewRouter(
	jwtSvc *jwt.Service,
	authH *handler.AuthHandler,
	orderH *handler.OrderHandler,
	ratingH *handler.RatingHandler,
	geoH *handler.GeoHandler,
	fleetH *handler.FleetHandler,
<<<<<<< HEAD
	driverStatsH *handler.DriverStatsHandler,
=======
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
	tariffH *handler.TariffHandler,
	adminH *handler.AdminHandler,
	swaggerH *handler.SwaggerHandler,
	fcmH *handler.FCMHandler,
) *Router {
	return &Router{
		engine:         gin.New(),
		jwtSvc:         jwtSvc,
		authHandler:    authH,
		orderHandler:   orderH,
		ratingHandler:  ratingH,
		geoHandler:     geoH,
		fleetHandler:   fleetH,
<<<<<<< HEAD
		driverStatsHandler: driverStatsH,
=======
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
		tariffHandler:  tariffH,
		adminHandler:   adminH,
		swaggerHandler: swaggerH,
		fcmHandler:     fcmH,
	}
}

func (r *Router) Setup() *gin.Engine {
	e := r.engine

	e.Use(gin.Recovery())
	e.Use(middleware.Logger())

	e.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	e.GET("/ws/v1/order/:id/location", func(c *gin.Context) {
		c.JSON(200, gin.H{"data": nil})
	})

	r.swaggerHandler.Register(e)

	authMW := middleware.Auth(r.jwtSvc)

	ws := e.Group("/ws/v1")
	ws.Use(authMW, middleware.RequireRole(entity.RoleDriver))
	{
		ws.GET("/driver/location", r.geoHandler.DriverStream)
	}

	api := e.Group("/api/v1")

	auth := api.Group("/auth")
	{
		auth.POST("/send-otp",          r.authHandler.SendOTP)
		auth.POST("/verify-otp",        r.authHandler.VerifyOTP)
		auth.POST("/register/customer", r.authHandler.RegisterCustomer)
		auth.POST("/register/driver",   r.authHandler.RegisterDriver)
		auth.POST("/register/fleet-owner", r.authHandler.RegisterFleetOwner)
		auth.POST("/refresh",           r.authHandler.Refresh)
	}

	api.POST("/me/fcm-token", authMW, r.fcmHandler.SaveToken)

	orders := api.Group("/orders")
	orders.Use(authMW)
	{
		orders.GET("",    r.orderHandler.List)
		orders.POST("",   middleware.RequireRole(entity.RoleCustomer), r.orderHandler.Create)
		orders.GET("/:id", r.orderHandler.GetByID)
		orders.PATCH("/:id/cancel",   middleware.RequireRole(entity.RoleCustomer, entity.RoleAdmin), r.orderHandler.Cancel)
		orders.PATCH("/:id/accept",   middleware.RequireRole(entity.RoleDriver), r.orderHandler.Accept)
		orders.PATCH("/:id/start",    middleware.RequireRole(entity.RoleDriver), r.orderHandler.Start)
		orders.PATCH("/:id/complete", middleware.RequireRole(entity.RoleDriver), r.orderHandler.Complete)
		orders.GET("/:id/location",   middleware.RequireRole(entity.RoleCustomer, entity.RoleDriver, entity.RoleFleetOwner, entity.RoleAdmin), r.geoHandler.GetOrderLocation)
	}

	api.POST("/ratings",           authMW, middleware.RequireRole(entity.RoleCustomer), r.ratingHandler.Rate)
	api.GET("/ratings/my",         authMW, r.ratingHandler.GetMyRatings)
	api.GET("/drivers/:id/rating", authMW, r.ratingHandler.GetDriverRating)

<<<<<<< HEAD
	api.GET("/drivers/me/stats",   authMW, middleware.RequireRole(entity.RoleDriver), r.driverStatsHandler.GetMyStats)

=======
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
	api.GET("/tariffs",            authMW, r.tariffHandler.List)
	api.POST("/tariffs/calculate", authMW, r.tariffHandler.Calculate)
	api.POST("/tariffs",           authMW, middleware.RequireRole(entity.RoleAdmin), r.tariffHandler.Create)

	fleet := api.Group("/fleet")
	fleet.Use(authMW, middleware.RequireRole(entity.RoleFleetOwner))
	{
		fleet.GET("",          r.fleetHandler.GetMyFleet)
<<<<<<< HEAD
		fleet.GET("/dashboard", r.fleetHandler.GetDashboard)
=======
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
		fleet.GET("/map",      r.fleetHandler.GetMap)
		fleet.GET("/drivers",  r.fleetHandler.GetDrivers)
		fleet.POST("/drivers", r.fleetHandler.AddDriver)
		fleet.GET("/vehicles", r.fleetHandler.GetVehicles)
	}

	api.POST("/vehicles",             authMW, middleware.RequireRole(entity.RoleFleetOwner, entity.RoleDriver), r.fleetHandler.AddVehicle)
	api.GET("/drivers/by-code/:code", authMW, r.fleetHandler.FindDriverByCode)

	admin := api.Group("/admin")
	admin.Use(authMW, middleware.RequireRole(entity.RoleAdmin))
	{
		admin.GET("/stats",  r.adminHandler.GetStats)
		admin.GET("/users",  r.adminHandler.ListUsers)
		admin.GET("/orders", r.adminHandler.ListOrders)
	}

	return e
<<<<<<< HEAD
}
=======
}
>>>>>>> d63406f9289b56fc77dbdd6f90c642f1693b1f4c
