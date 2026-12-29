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

	// Consulta: Etickets vê tudo; o organizador só vê os seus dados.
	view := auth.Group("", middleware.Roles(models.RoleAdmin, models.RoleSuper, models.RoleOrganizer))
	view.GET("/events", h.ListEvents)
	view.GET("/events/:id/report", h.EventReport)
	view.GET("/products", h.ListProducts)
	view.GET("/bars", h.ListBars)
	view.GET("/bars/:id/products", h.ListBarProducts)
	view.GET("/transactions", h.ListTransactions)

	// Administração: só Etickets.
	admin := auth.Group("", middleware.Roles(models.RoleAdmin))
	admin.GET("/organizers", h.ListOrganizers)
	admin.POST("/organizers", h.CreateOrganizer)
	admin.GET("/users", h.ListUsers)
	admin.POST("/users", h.CreateUser)
	admin.PATCH("/users/:id", h.UpdateUser)
	admin.POST("/events", h.CreateEvent)
	admin.PATCH("/events/:id", h.UpdateEvent)
	admin.POST("/events/:id/activate", h.ActivateEvent)
	admin.POST("/events/:id/close", h.CloseEvent)
	admin.GET("/events/:id/payment-methods", h.ListEventMethods)
	admin.PUT("/events/:id/payment-methods", h.SetEventMethods)
	admin.POST("/products", h.CreateProduct)
	admin.PATCH("/products/:id", h.UpdateProduct)
	admin.POST("/bars", h.CreateBar)
	admin.PATCH("/bars/:id", h.UpdateBar)
	admin.PUT("/bars/:id/products/:product_id", h.SetBarProduct)
	admin.DELETE("/bars/:id/products/:product_id", h.RemoveBarProduct)
	admin.GET("/bars/:id/users", h.ListBarUsers)
	admin.PUT("/bars/:id/users/:user_id", h.AddBarUser)
	admin.DELETE("/bars/:id/users/:user_id", h.RemoveBarUser)
	admin.GET("/terminals", h.ListTerminals)
	admin.POST("/terminals", h.CreateTerminal)
	admin.PATCH("/terminals/:id", h.UpdateTerminal)
	admin.POST("/terminals/:id/activation-code", h.NewActivationCode)
	admin.GET("/cards", h.ListCards)
	admin.POST("/cards", h.CreateCard)
	admin.POST("/cards/import", h.ImportCards)
	admin.PATCH("/cards/:id", h.UpdateCard)
	admin.GET("/payment-methods", h.ListPaymentMethods)
	admin.POST("/payment-methods", h.CreatePaymentMethod)
	admin.PATCH("/payment-methods/:id", h.UpdatePaymentMethod)
	admin.GET("/audit", h.ListAudit)
	return r, nil
}
