package http

import (
	"github.com/google/uuid"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/truck-delivery/platform/internal/delivery/http/handler"
	"github.com/truck-delivery/platform/internal/delivery/http/middleware"
	"github.com/truck-delivery/platform/internal/domain/entity"
	"github.com/truck-delivery/platform/pkg/jwt"
)

type Router struct {
	auditSink          middleware.AuditSink
	staffSource        middleware.StaffSource
	engine             *gin.Engine
	jwtSvc             *jwt.Service
	authHandler        *handler.AuthHandler
	orderHandler       *handler.OrderHandler
	ratingHandler      *handler.RatingHandler
	geoHandler         *handler.GeoHandler
	fleetHandler       *handler.FleetHandler
	driverStatsHandler *handler.DriverStatsHandler
	tariffHandler      *handler.TariffHandler
	adminHandler       *handler.AdminHandler
	exportHandler      *handler.ExportHandler
	deletionHandler    *handler.DeletionHandler
	swaggerHandler     *handler.SwaggerHandler
	fcmHandler         *handler.FCMHandler
	documentHandler    *handler.DocumentHandler
	supportHandler     *handler.SupportHandler
	boardHandler       *handler.BoardHandler
	nearbyHandler      *handler.NearbyHandler
	releaseHandler     *handler.AppReleaseHandler
	appFiles           *handler.AppFileHandler
	engageHandler      *handler.EngageHandler
	analyticsHandler   *handler.AnalyticsHandler
	vehTypes           *handler.VehicleTypeHandler
	callHandler        *handler.CallHandler
	overviewHandler    *handler.OverviewHandler
	adMessage          *handler.AdMessageHandler
	trucks             *handler.TruckHandler
	broadcasts         *handler.BroadcastHandler
	notifHandler       *handler.NotificationHandler
	touchLastSeen      func(uuid.UUID, entity.Visit)
}

// SetAnalytics подключает продуктовые метрики для админки.
func (r *Router) SetAnalytics(h *handler.AnalyticsHandler) *Router {
	r.analyticsHandler = h
	return r
}

// SetOverview подключает сводку первого экрана панели и список заявок
// с заказчиком и водителем.
func (r *Router) SetOverview(h *handler.OverviewHandler) *Router {
	r.overviewHandler = h
	return r
}

// SetCalls подключает запись нажатий "Позвонить" и их список в панели.
func (r *Router) SetCalls(h *handler.CallHandler) *Router {
	r.callHandler = h
	return r
}

// SetVehicleTypes подключает список машин, который ведут в админке.
func (r *Router) SetVehicleTypes(h *handler.VehicleTypeHandler) *Router {
	r.vehTypes = h
	return r
}

// SetAdMessage подключает сообщение автору объявления, которое правят в админке.
func (r *Router) SetAdMessage(h *handler.AdMessageHandler) *Router {
	r.adMessage = h
	return r
}

// SetTrucks подключает свободные машины для заказчиков.
func (r *Router) SetTrucks(h *handler.TruckHandler) *Router {
	r.trucks = h
	return r
}

// SetAppFiles подключает загрузку и раздачу файла приложения.
func (r *Router) SetAppFiles(h *handler.AppFileHandler) *Router {
	r.appFiles = h
	return r
}

// SetBroadcasts подключает рассылку водителям.
func (r *Router) SetBroadcasts(h *handler.BroadcastHandler) *Router {
	r.broadcasts = h
	return r
}

// SetPanelGuards подключает журнал действий и роли сотрудников панели.
func (r *Router) SetPanelGuards(audit middleware.AuditSink, staff middleware.StaffSource) *Router {
	r.auditSink = audit
	r.staffSource = staff
	return r
}

// SetNotifications подключает ленту уведомлений (колокольчик).
func (r *Router) SetNotifications(h *handler.NotificationHandler) *Router {
	r.notifHandler = h
	return r
}

// SetEngage подключает функции удержания: маршруты, обратный груз, заработок, избранное.
func (r *Router) SetEngage(h *handler.EngageHandler) *Router {
	r.engageHandler = h
	return r
}

func NewRouter(
	jwtSvc *jwt.Service,
	authH *handler.AuthHandler,
	orderH *handler.OrderHandler,
	ratingH *handler.RatingHandler,
	geoH *handler.GeoHandler,
	fleetH *handler.FleetHandler,
	driverStatsH *handler.DriverStatsHandler,
	tariffH *handler.TariffHandler,
	adminH *handler.AdminHandler,
	exportH *handler.ExportHandler,
	deletionH *handler.DeletionHandler,
	swaggerH *handler.SwaggerHandler,
	fcmH *handler.FCMHandler,
	documentH *handler.DocumentHandler,
	supportH *handler.SupportHandler,
	boardH *handler.BoardHandler,
	nearbyH *handler.NearbyHandler,
	releaseH *handler.AppReleaseHandler,
	touchLastSeen func(uuid.UUID, entity.Visit),
) *Router {
	return &Router{
		engine:             gin.New(),
		jwtSvc:             jwtSvc,
		authHandler:        authH,
		orderHandler:       orderH,
		ratingHandler:      ratingH,
		geoHandler:         geoH,
		fleetHandler:       fleetH,
		driverStatsHandler: driverStatsH,
		tariffHandler:      tariffH,
		adminHandler:       adminH,
		exportHandler:      exportH,
		deletionHandler:    deletionH,
		swaggerHandler:     swaggerH,
		fcmHandler:         fcmH,
		documentHandler:    documentH,
		supportHandler:     supportH,
		boardHandler:       boardH,
		nearbyHandler:      nearbyH,
		releaseHandler:     releaseH,
		touchLastSeen:      touchLastSeen,
	}
}

func (r *Router) Setup() *gin.Engine {
	e := r.engine

	e.Use(gin.Recovery())
	e.Use(middleware.Logger())
	e.Use(middleware.CORS())

	e.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	if r.appFiles != nil {
		e.GET("/download/:name", r.appFiles.Download)
		e.HEAD("/download/:name", r.appFiles.Download)
	}

	r.swaggerHandler.Register(e)

	authMW := middleware.Auth(r.jwtSvc)

	ws := e.Group("/ws/v1")
	ws.Use(authMW, middleware.RequireRole(entity.RoleDriver))
	{
		ws.GET("/driver/location", r.geoHandler.DriverStream)
	}

	api := e.Group("/api/v1")
	// Отметка последней активности: работает после авторизации, пишет в фоне
	// и не чаще раза в несколько минут на пользователя.
	if r.touchLastSeen != nil {
		api.Use(middleware.LastSeen(r.touchLastSeen))
	}

	auth := api.Group("/auth")
	auth.POST("/telegram", r.authHandler.TelegramAuth)
	auth.POST("/telegram/admin", r.authHandler.TelegramAdmin)
	{
		auth.POST("/send-otp", r.authHandler.SendOTP)
		auth.POST("/verify-otp", r.authHandler.VerifyOTP)
		auth.POST("/register/customer", r.authHandler.RegisterCustomer)
		auth.POST("/register/driver", r.authHandler.RegisterDriver)
		auth.POST("/register/fleet-owner", r.authHandler.RegisterFleetOwner)
		auth.POST("/refresh", r.authHandler.Refresh)
	}

	api.POST("/me/fcm-token", authMW, r.fcmHandler.SaveToken)
	api.DELETE("/me/fcm-token", authMW, r.fcmHandler.DeleteToken)
	if r.notifHandler != nil {
		api.GET("/me/notifications", authMW, r.notifHandler.List)
		api.GET("/me/notifications/unread", authMW, r.notifHandler.Unread)
		api.POST("/me/notifications/read", authMW, r.notifHandler.Read)
	}
	api.GET("/me", authMW, r.authHandler.Me)
	api.PATCH("/me", authMW, r.authHandler.UpdateMe)
	// Удаление аккаунта: из приложения — по токену, с сайта — заявкой.
	// И то и другое требует Google Play от приложений с регистрацией.
	api.DELETE("/me", authMW, r.authHandler.DeleteMe)
	api.POST("/account/delete-request", r.authHandler.RequestDeletion)
	api.POST("/me/invite-code", authMW, r.authHandler.RefreshInviteCode)

	// Сотрудник панели меняет заявки только с ролью, которой это разрешено.
	staffWrite := gin.HandlerFunc(func(c *gin.Context) { c.Next() })
	if r.staffSource != nil {
		staffWrite = middleware.StaffWrite(r.staffSource)
	}
	orders := api.Group("/orders")
	orders.Use(authMW)
	{
		orders.GET("", r.orderHandler.List)
		orders.POST("", middleware.RequireRole(entity.RoleCustomer), r.orderHandler.Create)
		orders.GET("/:id", r.orderHandler.GetByID)
		orders.GET("/:id/market", middleware.RequireRole(entity.RoleCustomer, entity.RoleAdmin, entity.RoleDispatcher), r.orderHandler.Market)
		orders.PATCH("/:id/cancel", middleware.RequireRole(entity.RoleCustomer, entity.RoleAdmin, entity.RoleDispatcher), staffWrite, r.orderHandler.Cancel)
		orders.PATCH("/:id/still", middleware.RequireRole(entity.RoleCustomer), r.orderHandler.Still)
		orders.PATCH("/:id/accept", middleware.RequireRole(entity.RoleDriver), r.orderHandler.Accept)
		orders.PATCH("/:id/release", middleware.RequireRole(entity.RoleDriver), r.orderHandler.ReleaseReservation)
		orders.PATCH("/:id/confirm-driver", middleware.RequireRole(entity.RoleCustomer, entity.RoleAdmin, entity.RoleDispatcher), staffWrite, r.orderHandler.ConfirmDriver)
		orders.PATCH("/:id/decline-driver", middleware.RequireRole(entity.RoleCustomer, entity.RoleAdmin, entity.RoleDispatcher), staffWrite, r.orderHandler.DeclineDriver)
		orders.PATCH("/:id/to-pickup", middleware.RequireRole(entity.RoleDriver), r.orderHandler.ToPickup)
		orders.PATCH("/:id/arrived", middleware.RequireRole(entity.RoleDriver), r.orderHandler.Arrived)
		orders.PATCH("/:id/loading", middleware.RequireRole(entity.RoleDriver), r.orderHandler.Loading)
		orders.PATCH("/:id/start", middleware.RequireRole(entity.RoleDriver), r.orderHandler.Start)
		orders.PATCH("/:id/complete", middleware.RequireRole(entity.RoleDriver), r.orderHandler.Complete)
		orders.PATCH("/:id/waiting/start", middleware.RequireRole(entity.RoleDriver), r.orderHandler.StartWaiting)
		orders.PATCH("/:id/waiting/stop", middleware.RequireRole(entity.RoleDriver), r.orderHandler.StopWaiting)
		orders.GET("/:id/location", middleware.RequireRole(entity.RoleCustomer, entity.RoleDriver, entity.RoleFleetOwner, entity.RoleAdmin, entity.RoleDispatcher), r.geoHandler.GetOrderLocation)
		if e := r.engageHandler; e != nil {
			// Обратный груз: водитель своего рейса, автопарк, админ и диспетчер.
			orders.GET("/:id/return-loads", middleware.RequireRole(entity.RoleDriver, entity.RoleFleetOwner, entity.RoleAdmin, entity.RoleDispatcher), e.ReturnLoads)
			orders.POST("/:id/repeat", middleware.RequireRole(entity.RoleCustomer), e.RepeatOrder)
		}
	}

	// Удержание: ради чего пользователь возвращается в приложение каждый день.
	if e := r.engageHandler; e != nil {
		routes := api.Group("/me/routes")
		routes.Use(authMW, middleware.RequireRole(entity.RoleDriver, entity.RoleFleetOwner))
		{
			routes.GET("", e.ListRoutes)
			routes.POST("", e.AddRoute)
			routes.PATCH("/:id", e.SetRouteActive)
			routes.DELETE("/:id", e.DeleteRoute)
		}
		api.PATCH("/me/digest", authMW, middleware.RequireRole(entity.RoleDriver, entity.RoleFleetOwner), e.SetDigest)
		api.PATCH("/me/board-alerts", authMW, middleware.RequireRole(entity.RoleDriver), e.SetBoardAlerts)
		api.PUT("/me/goal", authMW, middleware.RequireRole(entity.RoleDriver), e.SetGoal)
		api.GET("/drivers/me/earnings", authMW, middleware.RequireRole(entity.RoleDriver), e.DriverEarnings)
		api.GET("/fleet/earnings", authMW, middleware.RequireRole(entity.RoleFleetOwner), e.FleetEarnings)
		api.GET("/me/favorite-drivers", authMW, middleware.RequireRole(entity.RoleCustomer), e.FavoriteDrivers)
		api.POST("/me/favorite-drivers", authMW, middleware.RequireRole(entity.RoleCustomer), e.AddFavorite)
		api.DELETE("/me/favorite-drivers/:id", authMW, middleware.RequireRole(entity.RoleCustomer), e.RemoveFavorite)
		api.GET("/me/frequent-routes", authMW, middleware.RequireRole(entity.RoleCustomer), e.FrequentRoutes)
		api.GET("/me/report", authMW, middleware.RequireRole(entity.RoleCustomer, entity.RoleDriver), e.MonthlyReport)
	}

	// Приём координат водителя обычным HTTP (надёжнее WS в фоне).
	api.POST("/geo/location", authMW, middleware.RequireRole(entity.RoleDriver), r.geoHandler.PostLocation)

	api.POST("/ratings", authMW, middleware.RequireRole(entity.RoleCustomer), r.ratingHandler.Rate)
	api.GET("/ratings/my", authMW, r.ratingHandler.GetMyRatings)
	api.GET("/drivers/:id/rating", authMW, r.ratingHandler.GetDriverRating)

	api.GET("/drivers/me/stats", authMW, middleware.RequireRole(entity.RoleDriver), r.driverStatsHandler.GetMyStats)
	api.GET("/drivers/me/documents", authMW, middleware.RequireRole(entity.RoleDriver), r.documentHandler.ListMy)
	api.POST("/drivers/me/documents", authMW, middleware.RequireRole(entity.RoleDriver), r.documentHandler.AddMy)
	api.DELETE("/drivers/me/fleet", authMW, middleware.RequireRole(entity.RoleDriver), r.fleetHandler.LeaveFleet)

	// Проверка обновлений — без авторизации: приложение спрашивает при запуске
	api.GET("/app/version", middleware.WhoAmI(r.jwtSvc), r.releaseHandler.Check)

	if r.adMessage != nil {
		api.GET("/ad-message", r.adMessage.Get)
	}
	if r.trucks != nil {
		api.GET("/board/trucks", authMW, middleware.RequireRole(entity.RoleCustomer), r.trucks.List)
	}
	if r.vehTypes != nil {
		api.GET("/vehicle-types", r.vehTypes.List)
	}
	if r.callHandler != nil {
		api.POST("/calls", authMW, middleware.RequireRole(entity.RoleCustomer, entity.RoleDriver), r.callHandler.Save)
	}

	api.GET("/tariffs", authMW, r.tariffHandler.List)
	api.POST("/tariffs/calculate", authMW, r.tariffHandler.Calculate)
	api.POST("/tariffs", authMW, middleware.RequireRole(entity.RoleAdmin), r.tariffHandler.Create)
	api.PUT("/tariffs/:id", authMW, middleware.RequireRole(entity.RoleAdmin), r.tariffHandler.Update)

	// Доска объявлений: чтение — для водителей, управление каналами — для админа.
	api.GET("/board/ads", authMW, middleware.RequireRole(entity.RoleDriver), r.boardHandler.ListAds)
	api.GET("/board/ads/:id", authMW, middleware.RequireRole(entity.RoleDriver), r.boardHandler.GetAd)
	// Подбор выгодного маршрута: прямой груз против цепочки с догрузом.
	// Путь объявлен до «/board/ads/:id» не случайно — он в другой ветке и не конфликтует.
	api.GET("/board/routes", authMW, middleware.RequireRole(entity.RoleDriver), r.boardHandler.FindRoutes)
	adminBoard := api.Group("/admin/board")
	adminBoard.Use(authMW, middleware.RequireRole(entity.RoleAdmin))
	{
		// Объявления доски — чтобы админ видел, что собрал бот
		adminBoard.GET("/ads", r.boardHandler.AdminListAds)
		adminBoard.GET("/ads/:id", r.boardHandler.AdminGetAd)
		adminBoard.GET("/channels", r.boardHandler.ListChannels)
		adminBoard.POST("/channels", r.boardHandler.AddChannel)
		adminBoard.PATCH("/channels/:id", r.boardHandler.SetChannelActive)
		adminBoard.DELETE("/channels/:id", r.boardHandler.DeleteChannel)
	}

	fleet := api.Group("/fleet")
	fleet.Use(authMW, middleware.RequireRole(entity.RoleFleetOwner))
	{
		fleet.GET("", r.fleetHandler.GetMyFleet)
		fleet.GET("/dashboard", r.fleetHandler.GetDashboard)
		fleet.GET("/map", r.fleetHandler.GetMap)
		fleet.GET("/drivers", r.fleetHandler.GetDrivers)
		fleet.POST("/drivers", r.fleetHandler.AddDriver)
		fleet.GET("/vehicles", r.fleetHandler.GetVehicles)
		fleet.GET("/vehicles/lookup", r.fleetHandler.LookupVehicle)
		fleet.POST("/vehicles", r.fleetHandler.AddFleetVehicle)
		fleet.PATCH("/vehicles/:id/driver", r.fleetHandler.ReassignVehicle)
		fleet.DELETE("/vehicles/:id", r.fleetHandler.RemoveVehicle)
		fleet.POST("/orders/:id/assign", r.fleetHandler.AssignOrder)
		fleet.DELETE("/drivers/:id", r.fleetHandler.RemoveDriver)
	}

	api.POST("/vehicles", authMW, middleware.RequireRole(entity.RoleFleetOwner, entity.RoleDriver), r.fleetHandler.AddVehicle)
	api.GET("/vehicles/my", authMW, middleware.RequireRole(entity.RoleDriver), r.fleetHandler.GetMyVehicles)
	api.PATCH("/vehicles/:id", authMW, middleware.RequireRole(entity.RoleDriver), r.fleetHandler.UpdateVehicle)
	api.GET("/drivers/by-code/:code", authMW, r.fleetHandler.FindDriverByCode)

	support := api.Group("/support")
	support.Use(authMW)
	{
		support.POST("/tickets", r.supportHandler.Create)
		support.GET("/tickets/my", r.supportHandler.ListMy)
		support.POST("/tickets/:id/messages", r.supportHandler.Reply)
	}

	admin := api.Group("/admin")
	admin.Use(authMW, middleware.RequireRole(entity.RoleAdmin))
	if r.staffSource != nil {
		admin.Use(middleware.StaffAccess(r.staffSource))
	}
	if r.auditSink != nil {
		admin.Use(middleware.Audit(r.auditSink))
	}
	{
		admin.GET("/stats", r.adminHandler.GetStats)
		if r.analyticsHandler != nil {
			admin.GET("/analytics", r.analyticsHandler.Get)
		}
		if r.callHandler != nil {
			admin.GET("/calls", r.callHandler.List)
		}
		if r.broadcasts != nil {
			admin.GET("/broadcasts", r.broadcasts.List)
			admin.POST("/broadcasts", r.broadcasts.Create)
			admin.DELETE("/broadcasts/:id", r.broadcasts.Cancel)
		}
		if r.adMessage != nil {
			admin.GET("/rules/ad-message", r.adMessage.AdminGet)
			admin.PUT("/rules/ad-message", r.adMessage.Put)
			admin.DELETE("/rules/ad-message", r.adMessage.Reset)
		}
		if r.trucks != nil {
			admin.GET("/rules/trucks", r.trucks.AdminGet)
			admin.PUT("/rules/trucks", r.trucks.Put)
		}
		if r.vehTypes != nil {
			admin.GET("/vehicle-types", r.vehTypes.AdminList)
			admin.POST("/vehicle-types", r.vehTypes.Create)
			admin.PUT("/vehicle-types", r.vehTypes.Reorder)
			admin.PUT("/vehicle-types/:id", r.vehTypes.Update)
			admin.PATCH("/vehicle-types/:id", r.vehTypes.SetHidden)
		}
		admin.GET("/map", r.fleetHandler.AdminMap)
		admin.GET("/users", r.adminHandler.ListUsers)
		admin.PATCH("/users/:id/block", r.adminHandler.BlockUser)
		admin.PATCH("/users/:id/unblock", r.adminHandler.UnblockUser)
		if r.overviewHandler != nil {
			admin.GET("/overview", r.overviewHandler.Get)
			admin.GET("/orders", r.overviewHandler.Orders)
			admin.GET("/search", r.overviewHandler.Search)
			admin.PUT("/goals", r.overviewHandler.PutGoals)
			admin.GET("/people", r.overviewHandler.People)
			admin.GET("/people/:id", r.overviewHandler.Person)
			admin.GET("/orders/:id", r.overviewHandler.Order)
			// Отмена из панели идёт через этот адрес, чтобы попасть в журнал действий.
			admin.PATCH("/orders/:id/cancel", r.orderHandler.Cancel)
			admin.PATCH("/orders/:id/complete", r.orderHandler.AdminComplete)
			admin.GET("/audit", r.overviewHandler.Audit)
			admin.GET("/system", r.overviewHandler.System)
			admin.PUT("/rules/stale", r.overviewHandler.PutStaleRule)
			admin.GET("/team", r.overviewHandler.Team)
			admin.POST("/team/enable", r.overviewHandler.TeamEnable)
			admin.POST("/team", r.overviewHandler.TeamAdd)
			admin.PATCH("/team/:id", r.overviewHandler.TeamSetRole)
			admin.PUT("/team/:id/password", r.overviewHandler.TeamSetPassword)
			admin.DELETE("/team/:id", r.overviewHandler.TeamRemove)
		} else {
			admin.GET("/orders", r.adminHandler.ListOrders)
		}
		// Кто сейчас рядом с точкой и рассылка им «заявка поблизости»
		admin.GET("/app/releases", r.releaseHandler.List)
		admin.GET("/app/usage", r.releaseHandler.Usage)
		admin.POST("/app/releases", r.releaseHandler.Create)
		if r.appFiles != nil {
			admin.POST("/app/releases/file", r.appFiles.Upload)
		}
		admin.PATCH("/app/releases/:id", r.releaseHandler.Update)
		admin.DELETE("/app/releases/:id", r.releaseHandler.Delete)
		admin.GET("/drivers/nearby", r.nearbyHandler.List)
		admin.POST("/drivers/nearby/notify", r.nearbyHandler.Notify)
		admin.GET("/support/tickets", r.supportHandler.AdminList)

		// Выгрузка отчётов в Excel. Фильтры те же, что в панели, —
		// выгружается ровно то, что админ видит на экране.
		// Заявки на удаление аккаунта с сайта: Google требует разобрать
		// каждую в течение 30 дней.
		if e := r.engageHandler; e != nil {
			admin.GET("/documents", e.AdminListDocuments)
			admin.PATCH("/documents/:id", e.AdminReviewDocument)
		}
		admin.GET("/deletion-requests", r.deletionHandler.List)
		admin.PATCH("/deletion-requests/:id", r.deletionHandler.SetStatus)
		admin.POST("/deletion-requests/:id/execute", r.deletionHandler.Execute)

		admin.PUT("/me/password", r.authHandler.ChangeStaffPassword)
		admin.GET("/export/users.xlsx", r.exportHandler.Users)
		admin.GET("/export/orders.xlsx", r.exportHandler.Orders)
		admin.GET("/export/board.xlsx", r.exportHandler.Board)
		admin.PATCH("/support/tickets/:id", r.supportHandler.AdminUpdate)
	}

	return e
}
