package handlers

import (
	"crypto/subtle"
	"errors"
	"log"
	"net/http"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/llm"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/services"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/validations"
	"github.com/gin-gonic/gin"
)

func RegisterRoutes(router *gin.Engine, service *services.AgentService, agentAPIKey string) {
	router.POST("/api/v1/search", searchHandler(service))
	router.POST("/api/v1/purchases", purchaseHandler(service, agentAPIKey))
}

func purchaseHandler(service *services.AgentService, agentAPIKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if agentAPIKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "purchase endpoint is not configured"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Agent-API-Key")), []byte(agentAPIKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		var req models.CreatePurchaseRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		if err := validations.ValidateCreatePurchaseRequest(req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		purchase, err := service.CreatePurchase(ctx.Request.Context(), req)
		if err != nil {
			if errors.Is(err, services.ErrPurchaseNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment agent token is not configured"})
				return
			}
			if purchase.Order.ID != 0 {
				log.Printf("agent payment attempt for order %d failed: %v", purchase.Order.ID, err)
				ctx.JSON(http.StatusBadGateway, gin.H{"error": "payment attempt failed", "order": purchase.Order})
				return
			}
			log.Printf("agent purchase failed: %v", err)
			ctx.JSON(http.StatusBadGateway, gin.H{"error": "could not create purchase"})
			return
		}
		ctx.JSON(http.StatusCreated, purchase)
	}
}

func searchHandler(service *services.AgentService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var req models.SearchRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		if err := validations.ValidateSearchRequest(req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		response, err := service.Search(ctx.Request.Context(), req)
		if err != nil {
			switch {
			case errors.Is(err, services.ErrSearchNotConfigured):
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "natural-language search is not configured"})
			case errors.Is(err, llm.ErrRefusal):
				ctx.JSON(http.StatusBadRequest, gin.H{"error": "the request could not be interpreted as a product search"})
			default:
				log.Printf("agent search failed: %v", err)
				ctx.JSON(http.StatusBadGateway, gin.H{"error": "agent could not complete the product search"})
			}
			return
		}
		ctx.JSON(http.StatusOK, response)
	}
}
