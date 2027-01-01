package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/redisstore"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/services"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/validations"
	"github.com/gin-gonic/gin"
)

func RegisterPaymentRoutes(router *gin.Engine, service *services.PaymentService) {
	router.POST("/api/v1/payments", createPaymentHandler(service))
	router.POST("/api/v1/scheduled-payments", createScheduledPaymentHandler(service))
}

func createScheduledPaymentHandler(service *services.PaymentService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token, ok := bearerToken(ctx.GetHeader("Authorization"))
		if !ok {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "a bearer agent token is required"})
			return
		}
		var req models.CreateScheduledPaymentRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
		if err := validations.ValidateCreateScheduledPaymentRequest(req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		payment, err := service.CreateScheduledPayment(ctx.Request.Context(), token, req)
		if err != nil {
			writePaymentError(ctx, err)
			return
		}
		ctx.JSON(http.StatusCreated, payment)
	}
}

func createPaymentHandler(service *services.PaymentService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		token, ok := bearerToken(ctx.GetHeader("Authorization"))
		if !ok {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "a bearer agent token is required"})
			return
		}

		var req models.CreatePaymentRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
		if err := validations.ValidateCreatePaymentRequest(req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		payment, err := service.CreatePayment(ctx.Request.Context(), token, req)
		if err != nil {
			writePaymentError(ctx, err)
			return
		}
		ctx.JSON(http.StatusCreated, payment)
	}
}

func writePaymentError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, redisstore.ErrInvalidAgentToken):
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "agent token is invalid or expired"})
	case errors.Is(err, redisstore.ErrPerPaymentLimit):
		ctx.JSON(http.StatusForbidden, gin.H{"error": "payment exceeds token per-payment limit"})
	case errors.Is(err, redisstore.ErrTotalSpendLimit):
		ctx.JSON(http.StatusForbidden, gin.H{"error": "payment exceeds token total spend limit"})
	case errors.Is(err, services.ErrPaymentIntegrationNotConfigured):
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "ecommerce payment callback is not configured"})
	case errors.Is(err, services.ErrEcommerceOrderNotFound):
		ctx.JSON(http.StatusNotFound, gin.H{"error": "ecommerce order not found"})
	case errors.Is(err, services.ErrOrderNotAwaitingPayment), errors.Is(err, services.ErrOrderAmountMismatch):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrEcommerceOrderCheckFailed):
		ctx.JSON(http.StatusBadGateway, gin.H{"error": "could not verify ecommerce order"})
	case errors.Is(err, services.ErrPaymentCallbackFailed):
		ctx.JSON(http.StatusBadGateway, gin.H{"error": "ecommerce order confirmation failed"})
	default:
		internalError(ctx, err)
	}
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}
