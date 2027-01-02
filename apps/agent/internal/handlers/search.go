package handlers

import (
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/ecommerceclient"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/llm"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/paymentclient"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/services"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/validations"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func RegisterRoutes(router *gin.Engine, service *services.AgentService, agentAPIKey string) {
	router.POST("/api/v1/search", searchHandler(service, agentAPIKey))
	router.POST("/api/v1/purchases", purchaseHandler(service, agentAPIKey))
	router.POST("/api/v1/scheduled-purchases", scheduledPurchaseHandler(service, agentAPIKey))
	router.GET("/api/v1/purchase-history", purchaseHistoryHandler(service, agentAPIKey))
	router.GET("/api/v1/scheduled-purchases/:id", scheduledPaymentStatusHandler(service, agentAPIKey))
	router.DELETE("/api/v1/scheduled-purchases/:id", cancelScheduledPaymentHandler(service, agentAPIKey))
	router.GET("/api/v1/scheduled-purchases", scheduledPaymentsHandler(service, agentAPIKey))
}

func RegisterConfigRoute(router *gin.Engine, openAIKeyConfigured bool) {
	router.GET("/api/v1/config", func(ctx *gin.Context) {
		ctx.JSON(http.StatusOK, gin.H{"openai_api_key_configured": openAIKeyConfigured})
	})
}

func cancelScheduledPaymentHandler(service *services.AgentService, agentAPIKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if agentAPIKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "scheduled payment cancellation is not configured"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Agent-API-Key")), []byte(agentAPIKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		paymentID, err := uuid.Parse(ctx.Param("id"))
		if err != nil || paymentID == uuid.Nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid payment id"})
			return
		}
		payment, err := service.CancelScheduledPayment(ctx.Request.Context(), paymentID)
		if errors.Is(err, services.ErrScheduledPaymentNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "scheduled payment not found"})
			return
		}
		if errors.Is(err, services.ErrScheduledPaymentNotCancellable) {
			ctx.JSON(http.StatusConflict, gin.H{"code": "schedule_not_cancellable", "error": "This schedule has already started or finished and can no longer be cancelled."})
			return
		}
		if errors.Is(err, paymentclient.ErrStatusLookupNotConfigured) {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "scheduled payment cancellation is not configured"})
			return
		}
		if err != nil {
			log.Printf("scheduled payment cancellation failed: %v", err)
			ctx.JSON(http.StatusBadGateway, gin.H{"error": "could not cancel scheduled payment"})
			return
		}
		ctx.JSON(http.StatusOK, payment)
	}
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
		scheduled, err := service.CreateScheduledPurchaseWithToken(ctx.Request.Context(), req, ctx.GetHeader("X-Payment-Agent-Token"))
		if err != nil {
			var orderError *ecommerceclient.Error
			if errors.As(err, &orderError) {
				ctx.JSON(orderError.StatusCode, gin.H{"code": orderError.Code, "error": orderFailureMessage(orderError)})
				return
			}
			if errors.Is(err, services.ErrSearchNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "natural-language constraints are not configured"})
				return
			}
			if errors.Is(err, services.ErrPurchaseNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"code": "payment_token_required", "error": "Connect a Payment Provider token in Agent access before scheduling a payment."})
				return
			}
			if errors.Is(err, services.ErrAgentIdentityNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent identity is not configured"})
				return
			}
			var providerError *paymentclient.ProviderError
			if errors.As(err, &providerError) {
				ctx.JSON(providerError.StatusCode, gin.H{"code": providerError.Code, "error": paymentFailureMessage(providerError), "order": scheduled.Order})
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
		idempotencyKey, parseErr := requiredIdempotencyKey(ctx.GetHeader("Idempotency-Key"))
		if parseErr != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"code": "idempotency_key_required", "error": "Send a UUID Idempotency-Key with each purchase; reuse it when retrying the same purchase."})
			return
		}
		purchase, err := service.CreatePurchaseWithToken(ctx.Request.Context(), req, ctx.GetHeader("X-Payment-Agent-Token"), idempotencyKey)
		if err != nil {
			var orderError *ecommerceclient.Error
			if errors.As(err, &orderError) {
				ctx.JSON(orderError.StatusCode, gin.H{"code": orderError.Code, "error": orderFailureMessage(orderError)})
				return
			}
			if errors.Is(err, services.ErrSearchNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "natural-language constraints are not configured"})
				return
			}
			if errors.Is(err, services.ErrPurchaseNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"code": "payment_token_required", "error": "Connect a Payment Provider token in Agent access before purchasing."})
				return
			}
			if errors.Is(err, services.ErrAgentIdentityNotConfigured) {
				ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent identity is not configured"})
				return
			}
			var providerError *paymentclient.ProviderError
			if errors.As(err, &providerError) {
				ctx.JSON(providerError.StatusCode, gin.H{"code": providerError.Code, "error": paymentFailureMessage(providerError), "order": purchase.Order})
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

func orderFailureMessage(orderError *ecommerceclient.Error) string {
	switch orderError.Code {
	case "product_out_of_stock":
		return "That product no longer has enough stock. Refresh the search and choose an available item or lower the quantity."
	case "order_budget_exceeded":
		return "The selected order is above your order ceiling. Lower the quantity or increase the order ceiling in Agent."
	case "order_constraints_not_met":
		return "The selected items no longer match the requested price or currency constraints. Review the selection or search again."
	case "product_unavailable":
		return "One of the selected products is no longer available. Refresh the search and choose another item."
	case "idempotency_key_reused":
		return "This retry key was already used for a different purchase. Start a new purchase to receive a new key."
	default:
		return orderError.Message
	}
}

func requiredIdempotencyKey(raw string) (uuid.UUID, error) {
	key, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || key == uuid.Nil {
		return uuid.Nil, errors.New("invalid or missing idempotency key")
	}
	return key, nil
}

func paymentFailureMessage(providerError *paymentclient.ProviderError) string {
	switch providerError.Code {
	case "agent_token_invalid":
		return "The Payment Provider token is expired or revoked. Issue a fresh token and replace it in Agent access."
	case "payment_per_payment_limit":
		return "This order is above the token's per-payment limit. Lower the order total or issue a token with a higher per-payment limit."
	case "payment_total_limit":
		return "This order exceeds the token's remaining budget. Lower the order total or issue a token with a higher total limit."
	case "payment_currency_mismatch":
		return "The order currency does not match the token currency. Issue a token for the order currency."
	default:
		return providerError.Message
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

func searchHandler(service *services.AgentService, agentAPIKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if agentAPIKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"code": "agent_api_key_not_configured", "error": "Agent API key is not configured."})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Agent-API-Key")), []byte(agentAPIKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"code": "agent_api_key_required", "error": "Enter the Agent API key in Agent access before searching or comparing products."})
			return
		}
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
		if response.Criteria.Intent == "purchase" || response.Criteria.Intent == "schedule" {
			if len(response.Results) == 0 || len(response.UnmatchedItems) > 0 {
				ctx.JSON(http.StatusOK, response)
				return
			}
			items, ok := requestedPurchaseItems(response.Criteria, response.Results, response.Comparison)
			if !ok {
				ctx.JSON(http.StatusOK, response)
				return
			}
			request := models.CreatePurchaseRequest{
				Items: items, MaxTotalCents: response.Criteria.MaxTotalCents,
				MinPriceCents: response.Criteria.MinPriceCents, MaxPriceCents: response.Criteria.MaxPriceCents,
			}
			if response.Criteria.Currency != nil {
				request.Currency = *response.Criteria.Currency
			}
			if response.Criteria.Intent == "purchase" {
				idempotencyKey, parseErr := requiredIdempotencyKey(ctx.GetHeader("Idempotency-Key"))
				if parseErr != nil {
					ctx.JSON(http.StatusBadRequest, gin.H{"code": "idempotency_key_required", "error": "Send a UUID Idempotency-Key with each purchase; reuse it when retrying the same purchase."})
					return
				}
				purchase, purchaseErr := service.CreatePurchaseWithToken(ctx.Request.Context(), request, ctx.GetHeader("X-Payment-Agent-Token"), idempotencyKey)
				if purchaseErr != nil {
					if errors.Is(purchaseErr, services.ErrPurchaseHistorySave) {
						response.Action = &models.PurchaseAction{Kind: "purchase", Order: purchase.Order, Payment: purchase.Payment}
						ctx.JSON(http.StatusCreated, response)
						return
					}
					writeShoppingActionError(ctx, purchaseErr, purchase.Order)
					return
				}
				response.Action = &models.PurchaseAction{Kind: "purchase", Order: purchase.Order, Payment: purchase.Payment}
			} else {
				if response.Criteria.ScheduledAt == nil {
					ctx.JSON(http.StatusBadRequest, gin.H{"code": "schedule_time_required", "error": "I found a match, but could not determine a future schedule time. Please include a date and time, or use Schedule for."})
					return
				}
				scheduled, scheduleErr := service.CreateScheduledPurchaseWithToken(ctx.Request.Context(), models.CreateScheduledPurchaseRequest{
					Items: items, MaxTotalCents: request.MaxTotalCents, MinPriceCents: request.MinPriceCents,
					MaxPriceCents: request.MaxPriceCents, Currency: request.Currency, ScheduledAt: *response.Criteria.ScheduledAt,
				}, ctx.GetHeader("X-Payment-Agent-Token"))
				if scheduleErr != nil {
					writeShoppingActionError(ctx, scheduleErr, scheduled.Order)
					return
				}
				response.Action = &models.PurchaseAction{Kind: "schedule", Order: scheduled.Order, Payment: scheduled.Payment}
			}
			ctx.JSON(http.StatusCreated, response)
			return
		}
		ctx.JSON(http.StatusOK, response)
	}
}

func requestedPurchaseItems(criteria models.SearchCriteria, results []models.MatchedProduct, comparison *models.ProductComparison) ([]models.CreatePurchaseItemRequest, bool) {
	requested := criteria.RequestedItems
	if len(requested) == 0 && len(criteria.SearchTerms) > 0 {
		requested = []models.RequestedSearchItem{{SearchTerm: criteria.SearchTerms[0], Quantity: criteria.Quantity}}
	}
	if comparison != nil {
		if comparison.RecommendedProductID == nil {
			return nil, false
		}
		for _, result := range results {
			if result.Product.ID != *comparison.RecommendedProductID {
				continue
			}
			quantity := criteria.Quantity
			if len(requested) == 1 {
				quantity = requested[0].Quantity
			}
			if quantity < 1 {
				quantity = 1
			}
			return []models.CreatePurchaseItemRequest{{ProductID: result.Product.ID, Quantity: quantity}}, true
		}
		return nil, false
	}
	items := make([]models.CreatePurchaseItemRequest, 0, len(requested))
	itemIndex := make(map[uuid.UUID]int, len(requested))
	for _, item := range requested {
		var chosen *models.MatchedProduct
		for i := range results {
			if strings.EqualFold(results[i].MatchedTerm, item.SearchTerm) {
				chosen = &results[i]
				break
			}
		}
		if chosen == nil {
			return nil, false
		}
		if len(requested) == 1 && comparison != nil && comparison.RecommendedProductID != nil {
			for i := range results {
				if results[i].Product.ID == *comparison.RecommendedProductID {
					chosen = &results[i]
					break
				}
			}
		}
		if index, exists := itemIndex[chosen.Product.ID]; exists {
			items[index].Quantity += item.Quantity
		} else {
			itemIndex[chosen.Product.ID] = len(items)
			items = append(items, models.CreatePurchaseItemRequest{ProductID: chosen.Product.ID, Quantity: item.Quantity})
		}
	}
	return items, len(items) > 0
}

func writeShoppingActionError(ctx *gin.Context, err error, order models.Order) {
	var orderError *ecommerceclient.Error
	if errors.As(err, &orderError) {
		ctx.JSON(orderError.StatusCode, gin.H{"code": orderError.Code, "error": orderFailureMessage(orderError)})
		return
	}
	if errors.Is(err, services.ErrPurchaseNotConfigured) {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"code": "payment_token_required", "error": "Connect a Payment Provider token in Agent access before purchasing."})
		return
	}
	if errors.Is(err, services.ErrAgentIdentityNotConfigured) {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "agent identity is not configured"})
		return
	}
	var providerError *paymentclient.ProviderError
	if errors.As(err, &providerError) {
		ctx.JSON(providerError.StatusCode, gin.H{"code": providerError.Code, "error": paymentFailureMessage(providerError), "order": order})
		return
	}
	if order.ID != uuid.Nil {
		ctx.JSON(http.StatusBadGateway, gin.H{"code": "payment_attempt_failed", "error": "The order was created, but the Payment Provider could not confirm payment. Check payment status before retrying.", "order": order})
		return
	}
	log.Printf("natural-language shopping action failed: %v", err)
	ctx.JSON(http.StatusBadGateway, gin.H{"code": "shopping_action_failed", "error": "The Agent could not complete this purchase. Please try again or review the matches."})
}
