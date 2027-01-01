package main

import (
	"log"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/config"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/db"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/handlers"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/repository"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/services"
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

	historyRepository := repository.NewPurchaseHistoryRepository(pool)
	agentService := services.NewAgentService(cfg.OpenAIAPIKey, cfg.OpenAIModel, cfg.EcommerceBaseURL, cfg.EcommerceAgentServiceKey, cfg.PaymentProviderURL, cfg.PaymentProviderInternalKey, cfg.AgentID, historyRepository)

	router := gin.Default()
	router.GET("/health", handlers.HealthHandler)
	handlers.RegisterConfigRoute(router, strings.TrimSpace(cfg.OpenAIAPIKey) != "")
	handlers.RegisterRoutes(router, agentService, cfg.AgentAPIKey)
	if err := router.Run(cfg.HTTPAddress); err != nil {
		log.Fatalf("run HTTP server: %v", err)
	}
}
