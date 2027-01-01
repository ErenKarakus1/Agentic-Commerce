package main

import (
	"log"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/config"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/handlers"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/services"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.LoadConfig()
	agentService := services.NewAgentService(cfg.OpenAIAPIKey, cfg.OpenAIModel, cfg.EcommerceBaseURL, cfg.PaymentProviderURL, cfg.PaymentAgentToken)

	router := gin.Default()
	router.GET("/health", handlers.HealthHandler)
	handlers.RegisterRoutes(router, agentService, cfg.AgentAPIKey)
	if err := router.Run(cfg.HTTPAddress); err != nil {
		log.Fatalf("run HTTP server: %v", err)
	}
}
