package main

import (
	"context"
	"log"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/config"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/db"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/handlers"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/redisstore"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/repository"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/services"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.LoadConfig()

	tokenStore, err := redisstore.NewTokenStore(cfg.RedisAddress, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		log.Fatalf("connect to Redis: %v", err)
	}
	defer tokenStore.Close()

	pool, err := db.NewPool(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect to PostgreSQL: %v", err)
	}
	defer pool.Close()
	if err := db.RunMigrations(pool); err != nil {
		log.Fatalf("run database migrations: %v", err)
	}

	paymentRepository := repository.NewPaymentRepository(pool)
	paymentService := services.NewPaymentService(tokenStore, paymentRepository, cfg.EcommerceBaseURL, cfg.EcommercePaymentServiceKey)
	tokenService := services.NewTokenService(tokenStore, paymentRepository, paymentService)
	router := gin.Default()
	router.GET("/health", handlers.HealthHandler)
	handlers.RegisterTokenRoutes(router, tokenService, cfg.PaymentAdminKey)
	handlers.RegisterPaymentRoutes(router, paymentService, cfg.PaymentProviderInternalKey)
	go paymentService.RunScheduledPayments(context.Background())

	if err := router.Run(cfg.HTTPAddress); err != nil {
		log.Fatalf("run HTTP server: %v", err)
	}
}
