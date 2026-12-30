package routes

import (
	"log"
	"time"

	"cashless-system/config"
	"cashless-system/handlers"
	"cashless-system/middleware"
	"cashless-system/models"
	"cashless-system/services"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func New(db *gorm.DB, cfg *config.Config) (*gin.Engine, error) {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())
	if err := r.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, err
	}
	if len(cfg.AllowedOrigins) > 0 {
		r.Use(cors.New(cors.Config{
			AllowOrigins: cfg.AllowedOrigins,
			AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE"},
			AllowHeaders: []string{"Content-Type", "Authorization"},
			MaxAge:       12 * time.Hour,
		}))
	} else {
		log.Println("ALLOWED_ORIGINS vazio: o painel web noutro domínio não terá acesso à API")
	}

	h := &handlers.Handler{DB: db, Cfg: cfg, Money: services.Money{DB: db}, Limiter: middleware.NewLimiter(10, 15*time.Minute)}
	api := r.Group("/api/v2")
	api.GET("/health", func(c *gin.Context) {
		sqlDB, err := db.DB()
		if err == nil {
			err = sqlDB.PingContext(c.Request.Context())
		}
		if err != nil {
			c.JSON(503, gin.H{"status": "database_unavailable"})
			return
		}
		c.JSON(200, gin.H{"status": "ok"})
	})
	api.POST("/auth/login", h.Login)
	api.POST("/terminals/activate", h.ActivateTerminal)

	auth := api.Group("", middleware.Auth(db, cfg))
	auth.GET("/auth/me", h.Me)
	auth.POST("/auth/password", h.ChangePassword)

	// Aplicações de venda e recarga: exigem utilizador e terminal activado.
	pos := auth.Group("/pos", middleware.Terminal(db))
	pos.GET("/session", h.Session)
	pos.POST("/cards/lookup", h.LookupCard)
	pos.POST("/cards/codes", h.CardCodes)
	pos.GET("/operations/:key", h.Operation)
	pos.GET("/transactions", h.MyTransactions)
	pos.POST("/cards/pin", h.SetCardPIN)
	pos.POST("/purchases", h.Purchase)
	pos.POST("/recharges", h.Recharge)
	pos.POST("/refunds/quote", h.QuoteRefund)
	pos.POST("/refunds", h.Refund)
	pos.POST("/transactions/:id/reverse", h.Reverse)
	pos.POST("/cash/open", h.OpenCash)
	pos.POST("/cash/:id/close", h.CloseMyCash)
	pos.GET("/cash/last", h.LastCash)

	// Consulta: Etickets vê tudo; o organizador só vê os seus dados.
	view := auth.Group("", middleware.Roles(models.RoleAdmin, models.RoleSuper, models.RoleOrganizer, models.RoleViewer))
	view.GET("/events", h.ListEvents)
	view.GET("/events/:id/report", h.EventReport)
	view.GET("/events/:id/sales", h.SalesReport)
	view.GET("/products", h.ListProducts)
	view.GET("/bars", h.ListBars)
	view.GET("/bars/:id/products", h.ListBarProducts)
	view.GET("/transactions", h.ListTransactions)

	// Gestão: o organizador gere só o que é seu; cada handler aplica esse limite.
	manage := auth.Group("", middleware.Roles(models.RoleAdmin, models.RoleOrganizer))
	manage.GET("/users", h.ListUsers)
	manage.POST("/users", h.CreateUser)
	manage.PATCH("/users/:id", h.UpdateUser)
	manage.POST("/events", h.CreateEvent)
	manage.PATCH("/events/:id", h.UpdateEvent)
	manage.GET("/events/:id/payment-methods", h.ListEventMethods)
	manage.POST("/products", h.CreateProduct)
	manage.PATCH("/products/:id", h.UpdateProduct)
	manage.POST("/bars", h.CreateBar)
	manage.PATCH("/bars/:id", h.UpdateBar)
	manage.PUT("/bars/:id/products/:product_id", h.SetBarProduct)
	manage.DELETE("/bars/:id/products/:product_id", h.RemoveBarProduct)
	manage.GET("/bars/:id/users", h.ListBarUsers)
	manage.PUT("/bars/:id/users/:user_id", h.AddBarUser)
	manage.DELETE("/bars/:id/users/:user_id", h.RemoveBarUser)
	manage.GET("/terminals", h.ListTerminals)
	manage.GET("/payment-methods", h.ListPaymentMethods)
	manage.POST("/events/:id/submit", h.SubmitEvent)
	// Num organizador, estas duas exigem livre passe.
	manage.POST("/events/:id/activate", h.ActivateEvent)
	manage.PATCH("/terminals/:id", h.UpdateTerminal)

	// Num organizador, estas três exigem gestão própria.
	manage.POST("/events/:id/close", h.CloseEvent)
	manage.PUT("/events/:id/payment-methods", h.SetEventMethods)
	manage.POST("/terminals/:id/activation-code", h.NewActivationCode)

	// Caixas dos operadores de recarga: Etickets e, em gestão própria, o organizador.
	view.GET("/cash-sessions", h.CashAccess, h.ListCash)
	view.GET("/cash-sessions/:id", h.CashAccess, h.GetCash)
	cash := auth.Group("/cash-sessions", middleware.Roles(models.RoleAdmin, models.RoleSuper, models.RoleOrganizer), h.CashAccess)
	cash.POST("/:id/close", h.CloseCash)
	cash.POST("/:id/review", h.ReviewCash)

	// Administração: só Etickets.
	admin := auth.Group("", middleware.Roles(models.RoleAdmin))
	admin.GET("/organizers", h.ListOrganizers)
	admin.POST("/organizers", h.CreateOrganizer)
	admin.PUT("/organizers/:id/free-pass", h.SetPass)
	admin.POST("/events/:id/return", h.ReturnEvent)
	admin.POST("/terminals", h.CreateTerminal)
	admin.GET("/cards", h.ListCards)
	admin.POST("/cards", h.CreateCard)
	admin.POST("/cards/import", h.ImportCards)
	admin.PATCH("/cards/:id", h.UpdateCard)
	admin.POST("/payment-methods", h.CreatePaymentMethod)
	admin.PATCH("/payment-methods/:id", h.UpdatePaymentMethod)
	admin.GET("/audit", h.ListAudit)
	return r, nil
}
