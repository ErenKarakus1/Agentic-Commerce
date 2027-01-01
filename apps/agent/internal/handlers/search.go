package handlers

import (
	"crypto/subtle"
	"errors"
	"log"
	"net/http"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/llm"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/paymentclient"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/services"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/validations"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func RegisterRoutes(router *gin.Engine, service *services.AgentService, agentAPIKey string) {
	router.POST("/api/v1/search", searchHandler(service))
	router.POST("/api/v1/purchases", purchaseHandler(service, agentAPIKey))
	router.POST("/api/v1/scheduled-purchases", scheduledPurchaseHandler(service, agentAPIKey))
	router.GET("/api/v1/purchase-history", purchaseHistoryHandler(service, agentAPIKey))
	router.GET("/api/v1/scheduled-purchases/:id", scheduledPaymentStatusHandler(service, agentAPIKey))
	router.GET("/api/v1/scheduled-purchases", scheduledPaymentsHandler(service, agentAPIKey))
}

func scheduledPaymentsHandler(service *services.AgentService, agentAPIKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if agentAPIKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "scheduled purchase lookup is not configured"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Agent-API-Key")), []byte(agentAPIKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		payments, err := service.ScheduledPayments(ctx.Request.Context())
		if errors.Is(err, services.ErrAgentIdentityNotConfigured) {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent identity is not configured"})
			return
		}
		if errors.Is(err, paymentclient.ErrStatusLookupNotConfigured) {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "scheduled payment lookup is not configured"})
			return
		}
		if err != nil {
			log.Printf("scheduled payment list failed: %v", err)
			ctx.JSON(http.StatusBadGateway, gin.H{"error": "could not load scheduled payments"})
			return
		}
		ctx.JSON(http.StatusOK, payments)
	}
}

func scheduledPaymentStatusHandler(service *services.AgentService, agentAPIKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if agentAPIKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "scheduled purchase lookup is not configured"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Agent-API-Key")), []byte(agentAPIKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		id, err := uuid.Parse(ctx.Param("id"))
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment id"})
			return
		}
		payment, err := service.ScheduledPayment(ctx.Request.Context(), id)
		if errors.Is(err, services.ErrScheduledPaymentNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "scheduled payment not found"})
			return
		}
		if errors.Is(err, paymentclient.ErrStatusLookupNotConfigured) {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "scheduled payment lookup is not configured"})
			return
		}
		if err != nil {
			log.Printf("scheduled payment lookup failed: %v", err)
			ctx.JSON(http.StatusBadGateway, gin.H{"error": "could not load scheduled payment"})
			return
		}
		ctx.JSON(http.StatusOK, payment)
	}
}

func scheduledPurchaseHandler(service *services.AgentService, agentAPIKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if agentAPIKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "scheduled purchase endpoint is not configured"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Agent-API-Key")), []byte(agentAPIKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		var req models.CreateScheduledPurchaseRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		if err := validations.ValidateCreateScheduledPurchaseRequest(req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		scheduled, err := service.CreateScheduledPurchase(ctx.Request.Context(), req)
		if err != nil {
			if errors.Is(err, services.ErrSearchNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "natural-language constraints are not configured"})
				return
			}
			if errors.Is(err, services.ErrPurchaseNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment agent token is not configured"})
				return
			}
			if errors.Is(err, services.ErrAgentIdentityNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent identity is not configured"})
				return
			}
			if scheduled.Order.ID != uuid.Nil {
				log.Printf("scheduled payment for order %d failed: %v", scheduled.Order.ID, err)
				ctx.JSON(http.StatusBadGateway, gin.H{"error": "could not schedule payment", "order": scheduled.Order})
				return
			}
			log.Printf("scheduled purchase failed: %v", err)
			ctx.JSON(http.StatusBadGateway, gin.H{"error": "could not create scheduled purchase"})
			return
		}
		ctx.JSON(http.StatusCreated, scheduled)
	}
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
			if errors.Is(err, services.ErrSearchNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "natural-language constraints are not configured"})
				return
			}
			if errors.Is(err, services.ErrPurchaseNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment agent token is not configured"})
				return
			}
			if errors.Is(err, services.ErrAgentIdentityNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent identity is not configured"})
				return
			}
			if errors.Is(err, services.ErrPurchaseHistorySave) {
				log.Printf("purchase %d succeeded but history was not saved: %v", purchase.Order.ID, err)
				ctx.JSON(http.StatusCreated, purchase)
				return
			}
			if purchase.Order.ID != uuid.Nil {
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

func purchaseHistoryHandler(service *services.AgentService, agentAPIKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if agentAPIKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "purchase history is not configured"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Agent-API-Key")), []byte(agentAPIKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		history, err := service.PurchaseHistory(ctx.Request.Context())
		if errors.Is(err, services.ErrAgentIdentityNotConfigured) {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent identity is not configured"})
			return
		}
		if err != nil {
			log.Printf("purchase history lookup failed: %v", err)
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": "could not load purchase history"})
			return
		}
		ctx.JSON(http.StatusOK, history)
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
