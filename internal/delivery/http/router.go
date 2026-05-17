package http

import (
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
	tariffHandler  *handler.TariffHandler
	adminHandler   *handler.AdminHandler
	swaggerHandler *handler.SwaggerHandler
}

func NewRouter(
	jwtSvc *jwt.Service,
	authH *handler.AuthHandler,
	orderH *handler.OrderHandler,
	ratingH *handler.RatingHandler,
	geoH *handler.GeoHandler,
	fleetH *handler.FleetHandler,
	tariffH *handler.TariffHandler,
	adminH *handler.AdminHandler,
	swaggerH *handler.SwaggerHandler,
) *Router {
	return &Router{
		engine:        gin.New(),
		jwtSvc:        jwtSvc,
		authHandler:   authH,
		orderHandler:  orderH,
		ratingHandler: ratingH,
		geoHandler:    geoH,
		fleetHandler:  fleetH,
		tariffHandler: tariffH,
		adminHandler:  adminH,
		swaggerHandler: swaggerH,
	}
}

func (r *Router) Setup() *gin.Engine {
	e := r.engine
	e.Use(middleware.Logger())
	e.Use(middleware.CORS())
	e.Use(gin.Recovery())

	// ─── Swagger UI ──────────────────────────────────────────────────────────
	e.GET("/swagger/*any", r.swaggerHandler.UI())

	e.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	// ─── Auth (public) ────────────────────────────────────────────────────────
	auth := e.Group("/api/v1/auth")
	{
		auth.POST("/send-otp", r.authHandler.SendOTP)
		auth.POST("/verify-otp", r.authHandler.VerifyOTP)
		auth.POST("/register/customer", r.authHandler.RegisterCustomer)
		auth.POST("/register/driver", r.authHandler.RegisterDriver)
		auth.POST("/register/fleet-owner", r.authHandler.RegisterFleetOwner)
		auth.POST("/refresh", r.authHandler.Refresh)
	}

	// ─── Authenticated routes ─────────────────────────────────────────────────
	authMW := middleware.Auth(r.jwtSvc)

	// WebSocket — геолокация водителя
	// Legacy redirect для старых версий приложения
	e.GET("/ws/v1/order/:id/location", func(c *gin.Context) {
		c.JSON(200, gin.H{"data": nil, "message": "use /api/v1/orders/:id/location"})
	})

	ws := e.Group("/ws/v1")
	ws.Use(authMW, middleware.RequireRole(entity.RoleDriver))
	{
		ws.GET("/driver/location", r.geoHandler.DriverStream)
	}

	api := e.Group("/api/v1")
	api.Use(authMW)
	{
		// ─── Orders ───────────────────────────────────────────────────────────
		orders := api.Group("/orders")
		{
			// Заказчик создаёт и смотрит свои заявки
			orders.POST("",
				middleware.RequireRole(entity.RoleCustomer),
				r.orderHandler.Create,
			)
			orders.GET("",
				middleware.RequireRole(
					entity.RoleCustomer,
					entity.RoleDriver,
					entity.RoleAdmin,
					entity.RoleDispatcher,
					entity.RoleFleetOwner,
				),
				r.orderHandler.List,
			)
			orders.GET("/:id",
				middleware.RequireRole(
					entity.RoleCustomer,
					entity.RoleDriver,
					entity.RoleAdmin,
					entity.RoleDispatcher,
				),
				r.orderHandler.GetByID,
			)
			orders.PATCH("/:id/cancel",
				middleware.RequireRole(
					entity.RoleCustomer,
					entity.RoleAdmin,
					entity.RoleDispatcher,
				),
				r.orderHandler.Cancel,
			)
			orders.PATCH("/:id/accept",
				middleware.RequireRole(entity.RoleDriver),
				r.orderHandler.Accept,
			)
			orders.PATCH("/:id/start",
				middleware.RequireRole(entity.RoleDriver),
				r.orderHandler.Start,
			)
			orders.PATCH("/:id/complete",
				middleware.RequireRole(entity.RoleDriver),
				r.orderHandler.Complete,
			)
			// Геолокация по заказу
			orders.GET("/:id/location",
				middleware.RequireRole(
					entity.RoleCustomer,
					entity.RoleDriver,
					entity.RoleFleetOwner,
					entity.RoleAdmin,
					entity.RoleDispatcher,
				),
				r.geoHandler.GetOrderLocation,
			)
		}

		// ─── Ratings ──────────────────────────────────────────────────────────
		api.GET("/ratings/my", authMW, r.ratingHandler.GetMyRatings)
		api.POST("/ratings",
			middleware.RequireRole(entity.RoleCustomer),
			r.ratingHandler.Rate,
		)
		api.GET("/drivers/:id/rating",
			r.ratingHandler.GetDriverRating,
		)

		// ─── Fleet ──────────────────────────────────────────────────────
		fleet := api.Group("/fleet")
		fleet.Use(middleware.RequireRole(entity.RoleFleetOwner))
		{
			fleet.GET("", r.fleetHandler.GetMyFleet)
			fleet.GET("/map", r.fleetHandler.GetMap)
			fleet.POST("/drivers", r.fleetHandler.AddDriver)
			fleet.POST("/vehicles", r.fleetHandler.AddVehicle)
		}

		// ─── Admin ──────────────────────────────────────────────────────
		adm := api.Group("/admin")
		adm.Use(middleware.RequireRole(entity.RoleAdmin, entity.RoleDispatcher))
		{
			adm.GET("/stats", r.adminHandler.GetStats)
			adm.GET("/users", r.adminHandler.ListUsers)
			adm.PATCH("/users/:id/block",
				middleware.RequireRole(entity.RoleAdmin),
				r.adminHandler.BlockUser,
			)
			adm.PATCH("/users/:id/unblock",
				middleware.RequireRole(entity.RoleAdmin),
				r.adminHandler.UnblockUser,
			)
			adm.GET("/orders", r.adminHandler.ListOrders)
			adm.GET("/tariffs",
				middleware.RequireRole(entity.RoleAdmin),
				r.tariffHandler.List,
			)
			adm.POST("/tariffs",
				middleware.RequireRole(entity.RoleAdmin),
				r.tariffHandler.Create,
			)
			adm.PUT("/tariffs/:id",
				middleware.RequireRole(entity.RoleAdmin),
				r.tariffHandler.Update,
			)
		}
	}

	return e
}
