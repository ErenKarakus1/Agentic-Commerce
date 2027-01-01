package main

import (
	"log"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/config"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/handlers"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/redisstore"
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

	tokenService := services.NewTokenService(tokenStore)
	router := gin.Default()
	router.GET("/health", handlers.HealthHandler)
	handlers.RegisterTokenRoutes(router, tokenService, cfg.PaymentAdminKey)

	if err := router.Run(cfg.HTTPAddress); err != nil {
		log.Fatalf("run HTTP server: %v", err)
	}
}
