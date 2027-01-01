package main

import (
	"log"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/config"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/db"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/handlers"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/repository"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/services"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.LoadConfig()

	pool, err := db.NewPool(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect to PostgreSQL: %v", err)
	}
	defer pool.Close()

	if err := db.RunMigrations(pool); err != nil {
		log.Fatalf("run database migrations: %v", err)
	}

	catalogRepository := repository.NewCatalogRepository(pool)
	catalogService := services.NewCatalogService(catalogRepository)

	router := gin.Default()
	router.GET("/health", handlers.HealthHandler)
	handlers.RegisterCatalogRoutes(router, catalogService, cfg.PaymentServiceKey, cfg.EcommerceAdminKey, cfg.AgentServiceKey)

	if err := router.Run(cfg.HTTPAddress); err != nil {
		log.Fatalf("run HTTP server: %v", err)
	}
}
