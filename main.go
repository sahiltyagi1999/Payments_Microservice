package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"payments-service/config"
	"payments-service/db"
	"payments-service/handlers"
	"payments-service/middleware"
	"payments-service/services"
)

func main() {
	cfg := config.Load()

	database, err := db.New(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer database.Close()

	if err := database.InitSchema(context.Background()); err != nil {
		log.Fatalf("db schema init: %v", err)
	}

	razorpayService := services.NewRazorpayService(cfg.RazorpayKeyID, cfg.RazorpayKeySecret)
	paymentService := services.NewPaymentService(database, razorpayService)

	orderHandler := handlers.NewOrderHandler(paymentService)
	paymentHandler := handlers.NewPaymentHandler(paymentService)

	// PRODUCTION ONLY: Jab public domain ho aur Razorpay dashboard mein webhook URL set kar lo tab
	// neeche ki do cheezein uncomment karna:
	//   1. webhookHandler line (yahan)
	//   2. router.POST("/api/v1/webhook", ...) line (neeche routes section mein)
	// webhookHandler := handlers.NewWebhookHandler(paymentService, razorpayService, cfg.WebhookSecret)
	_ = razorpayService

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(middleware.Recovery(), middleware.RequestLogger(), middleware.CORS())

	router.GET("/health", func(c *gin.Context) {
		if err := database.HealthCheck(c.Request.Context()); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"status":   "unhealthy",
				"database": "disconnected",
				"error":    err.Error(),
			})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":    "healthy",
			"service":   "payments-microservice",
			"database":  "connected",
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	})

	// PRODUCTION ONLY: webhookHandler line (upar) uncomment karne ke baad yeh bhi uncomment karo
	// router.POST("/api/v1/webhook", webhookHandler.HandleWebhook)

	api := router.Group("/api/v1")
	api.Use(middleware.APIKeyAuth(cfg.APIKey))
	{
		api.POST("/orders", orderHandler.CreateOrder)
		api.POST("/payments/verify", paymentHandler.VerifyPayment)
		api.GET("/payments/:order_id", paymentHandler.GetPaymentStatus)
	}

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("server listening on :%s", cfg.Port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Printf("forced shutdown: %v", err)
	}

	log.Println("server stopped")
}
