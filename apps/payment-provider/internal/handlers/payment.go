package handlers

import (
	"crypto/subtle"
	"errors"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/repository"
	"github.com/google/uuid"
	"net/http"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/redisstore"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/services"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/validations"
	"github.com/gin-gonic/gin"
)

func RegisterPaymentRoutes(router *gin.Engine, service *services.PaymentService, internalKey string) {
	router.POST("/api/v1/payments", createPaymentHandler(service))
	router.POST("/api/v1/scheduled-payments", createScheduledPaymentHandler(service))
	router.GET("/api/v1/internal/payments/:id", getPaymentHandler(service, internalKey))
	router.GET("/api/v1/internal/agents/:agent_id/scheduled-payments", listScheduledPaymentsHandler(service, internalKey))
	router.DELETE("/api/v1/internal/agents/:agent_id/scheduled-payments/:id", cancelScheduledPaymentHandler(service, internalKey))
}

func cancelScheduledPaymentHandler(service *services.PaymentService, internalKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if internalKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "scheduled payment cancellation is not configured"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Payment-Provider-Service-Key")), []byte(internalKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		agentID, agentErr := uuid.Parse(ctx.Param("agent_id"))
		paymentID, paymentErr := uuid.Parse(ctx.Param("id"))
		if agentErr != nil || agentID == uuid.Nil || paymentErr != nil || paymentID == uuid.Nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid agent or payment id"})
			return
		}
		payment, err := service.CancelScheduledPayment(ctx.Request.Context(), agentID, paymentID)
		if errors.Is(err, repository.ErrPaymentNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "scheduled payment not found"})
			return
		}
		if errors.Is(err, repository.ErrScheduleNotCancellable) {
			ctx.JSON(http.StatusConflict, gin.H{"code": "schedule_not_cancellable", "error": "This schedule has already started or finished and can no longer be cancelled."})
			return
		}
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, payment)
	}
}

func listScheduledPaymentsHandler(service *services.PaymentService, internalKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if internalKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment status lookup is not configured"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Payment-Provider-Service-Key")), []byte(internalKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		agentID, err := uuid.Parse(ctx.Param("agent_id"))
		if err != nil || agentID == uuid.Nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid agent id"})
			return
		}
		payments, err := service.ListScheduledPayments(ctx.Request.Context(), agentID)
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, payments)
	}
}

func getPaymentHandler(service *services.PaymentService, internalKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if internalKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment status lookup is not configured"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Payment-Provider-Service-Key")), []byte(internalKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		id, err := uuid.Parse(ctx.Param("id"))
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment id"})
			return
		}
		payment, err := service.GetPayment(ctx.Request.Context(), id)
		if errors.Is(err, repository.ErrPaymentNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "payment not found"})
			return
		}
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, payment)
	}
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

		idempotencyKey, parseErr := uuid.Parse(strings.TrimSpace(ctx.GetHeader("Idempotency-Key")))
		if parseErr != nil || idempotencyKey == uuid.Nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"code": "idempotency_key_required", "error": "a UUID Idempotency-Key is required"})
			return
		}
		payment, err := service.CreatePayment(ctx.Request.Context(), token, req, idempotencyKey)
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
		ctx.JSON(http.StatusUnauthorized, gin.H{"code": "agent_token_invalid", "error": "agent token is invalid, expired, or revoked"})
	case errors.Is(err, redisstore.ErrPerPaymentLimit):
		ctx.JSON(http.StatusForbidden, gin.H{"code": "payment_per_payment_limit", "error": "payment exceeds the token's per-payment limit"})
	case errors.Is(err, redisstore.ErrTotalSpendLimit):
		ctx.JSON(http.StatusForbidden, gin.H{"code": "payment_total_limit", "error": "payment exceeds the token's remaining total budget"})
	case errors.Is(err, redisstore.ErrTokenCurrencyMismatch):
		ctx.JSON(http.StatusForbidden, gin.H{"code": "payment_currency_mismatch", "error": "payment currency does not match the token currency"})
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
	case errors.Is(err, services.ErrIdempotencyKeyRequired):
		ctx.JSON(http.StatusBadRequest, gin.H{"code": "idempotency_key_required", "error": "a UUID Idempotency-Key is required"})
	case errors.Is(err, repository.ErrIdempotencyConflict), errors.Is(err, redisstore.ErrIdempotencyConflict):
		ctx.JSON(http.StatusConflict, gin.H{"code": "idempotency_key_reused", "error": "Idempotency-Key was already used for a different payment"})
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
