package handlers

import (
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/repository"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/services"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/validations"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func RegisterCatalogRoutes(router *gin.Engine, service *services.CatalogService, paymentServiceKey, ecommerceAdminKey, agentServiceKey string) {
	api := router.Group("/api/v1")
	api.GET("/shops", listShopsHandler(service))
	api.GET("/shops/:id", getShopHandler(service))
	api.POST("/shops", createShopHandler(service, ecommerceAdminKey))
	api.GET("/products", listProductsHandler(service))
	api.GET("/products/:id", getProductHandler(service))
	api.POST("/products", createProductHandler(service, ecommerceAdminKey))
	api.PUT("/products/:id", updateProductHandler(service, ecommerceAdminKey))
	api.DELETE("/products/:id", archiveProductHandler(service, ecommerceAdminKey))
	api.POST("/orders", createOrderHandler(service, agentServiceKey))
	api.GET("/orders/:id", getOrderHandler(service, agentServiceKey))
	api.GET("/order-tracking/:id", publicOrderTrackingHandler(service))
	api.GET("/internal/orders/:id/payment-details", getOrderPaymentDetailsHandler(service, paymentServiceKey))
	api.POST("/internal/orders/:id/payment-confirmation", confirmOrderPaymentHandler(service, paymentServiceKey))
	api.POST("/internal/orders/:id/payment-cancellation", cancelOrderPaymentHandler(service, paymentServiceKey))
	api.POST("/internal/orders/:id/payment-failure", failOrderPaymentHandler(service, agentServiceKey))
}

func cancelOrderPaymentHandler(service *services.CatalogService, paymentServiceKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !requireServiceKey(ctx, "X-Payment-Service-Key", paymentServiceKey, "payment confirmation is not configured") {
			return
		}
		orderID, err := uuid.Parse(ctx.Param("id"))
		if err != nil || orderID == uuid.Nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
			return
		}
		if err := service.CancelOrderPayment(ctx.Request.Context(), orderID); errors.Is(err, repository.ErrOrderNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else if errors.Is(err, repository.ErrOrderNotPayable) {
			ctx.JSON(http.StatusConflict, gin.H{"error": "order is no longer pending payment"})
		} else if err != nil {
			internalError(ctx, err)
		} else {
			ctx.Status(http.StatusNoContent)
		}
	}
}

func failOrderPaymentHandler(service *services.CatalogService, agentServiceKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !requireServiceKey(ctx, "X-Ecommerce-Agent-Service-Key", agentServiceKey, "Agent order service is not configured") {
			return
		}
		orderID, err := uuid.Parse(ctx.Param("id"))
		if err != nil || orderID == uuid.Nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
			return
		}
		if err := service.FailOrderPayment(ctx.Request.Context(), orderID); errors.Is(err, repository.ErrOrderNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		} else if errors.Is(err, repository.ErrOrderPaymentNotPending) {
			ctx.JSON(http.StatusConflict, gin.H{"error": "order payment is not pending"})
		} else if err != nil {
			internalError(ctx, err)
		} else {
			ctx.Status(http.StatusNoContent)
		}
	}
}

func getOrderHandler(service *services.CatalogService, agentServiceKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !requireServiceKey(ctx, "X-Ecommerce-Agent-Service-Key", agentServiceKey, "Agent order lookup is not configured") {
			return
		}
		orderID, err := uuid.Parse(ctx.Param("id"))
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
			return
		}
		order, err := service.GetOrder(ctx.Request.Context(), orderID)
		if errors.Is(err, repository.ErrOrderNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
			return
		}
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, order)
	}
}

func publicOrderTrackingHandler(service *services.CatalogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		orderID, err := uuid.Parse(ctx.Param("id"))
		if err != nil || orderID == uuid.Nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
			return
		}
		order, err := service.GetOrder(ctx.Request.Context(), orderID)
		if errors.Is(err, repository.ErrOrderNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
			return
		}
		if err != nil {
			internalError(ctx, err)
			return
		}
		items := make([]models.OrderTrackingItem, 0, len(order.Items))
		for _, item := range order.Items {
			items = append(items, models.OrderTrackingItem{
				ProductName: item.ProductName, UnitPriceCents: item.UnitPriceCents,
				Quantity: item.Quantity, SubtotalCents: item.SubtotalCents,
			})
		}
		ctx.JSON(http.StatusOK, models.OrderTrackingResponse{
			ID: order.ID, Status: order.Status, Currency: order.Currency,
			TotalCents: order.TotalCents, Items: items,
			CreatedAt: order.CreatedAt, PaidAt: order.PaidAt,
		})
	}
}

func archiveProductHandler(service *services.CatalogService, adminKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !requireServiceKey(ctx, "X-Ecommerce-Admin-Key", adminKey, "catalog administration is not configured") {
			return
		}
		productID, ok := parseResourceID(ctx, "product")
		if !ok {
			return
		}
		if err := service.ArchiveProduct(ctx.Request.Context(), productID); errors.Is(err, repository.ErrProductNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
		} else if err != nil {
			internalError(ctx, err)
		} else {
			ctx.Status(http.StatusNoContent)
		}
	}
}

func updateProductHandler(service *services.CatalogService, adminKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !requireServiceKey(ctx, "X-Ecommerce-Admin-Key", adminKey, "catalog administration is not configured") {
			return
		}
		productID, ok := parseResourceID(ctx, "product")
		if !ok {
			return
		}
		var req models.UpdateProductRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		product, err := service.UpdateProduct(ctx.Request.Context(), productID, req)
		if errors.Is(err, repository.ErrProductNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
			return
		}
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusOK, product)
	}
}

func getOrderPaymentDetailsHandler(service *services.CatalogService, paymentServiceKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if paymentServiceKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment service access is not configured"})
			return
		}
		if subtle.ConstantTimeCompare([]byte(ctx.GetHeader("X-Payment-Service-Key")), []byte(paymentServiceKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		orderID, err := uuid.Parse(ctx.Param("id"))
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
			return
		}
		details, err := service.GetOrderPaymentDetails(ctx.Request.Context(), orderID)
		if errors.Is(err, repository.ErrOrderNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
			return
		}
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, details)
	}
}

func getShopHandler(service *services.CatalogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		shopID, ok := parseResourceID(ctx, "shop")
		if !ok {
			return
		}
		shop, err := service.GetShop(ctx.Request.Context(), shopID)
		if errors.Is(err, repository.ErrShopNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "shop not found"})
			return
		}
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, shop)
	}
}

func getProductHandler(service *services.CatalogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		productID, ok := parseResourceID(ctx, "product")
		if !ok {
			return
		}
		product, err := service.GetProduct(ctx.Request.Context(), productID)
		if errors.Is(err, repository.ErrProductNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
			return
		}
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, product)
	}
}

func parseResourceID(ctx *gin.Context, resource string) (uuid.UUID, bool) {
	id, err := uuid.Parse(ctx.Param("id"))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid " + resource + " id"})
		return uuid.Nil, false
	}
	return id, true
}

func confirmOrderPaymentHandler(service *services.CatalogService, paymentServiceKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if paymentServiceKey == "" {
			ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment confirmation is not configured"})
			return
		}
		providedKey := ctx.GetHeader("X-Payment-Service-Key")
		if subtle.ConstantTimeCompare([]byte(providedKey), []byte(paymentServiceKey)) != 1 {
			ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		orderID, err := uuid.Parse(ctx.Param("id"))
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid order id"})
			return
		}
		var req models.PaymentConfirmationRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
		if err := validations.ValidatePaymentConfirmationRequest(req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		if err := service.ConfirmOrderPayment(ctx.Request.Context(), orderID, req); err != nil {
			switch {
			case errors.Is(err, repository.ErrOrderNotFound):
				ctx.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
			case errors.Is(err, repository.ErrOrderNotPayable):
				ctx.JSON(http.StatusConflict, gin.H{"error": "order is not awaiting payment"})
			case errors.Is(err, repository.ErrPaymentAmountMismatch):
				ctx.JSON(http.StatusConflict, gin.H{"error": "payment amount or currency does not match order"})
			case errors.Is(err, repository.ErrPaymentReferenceConflict):
				ctx.JSON(http.StatusConflict, gin.H{"error": "payment reference is already in use"})
			default:
				internalError(ctx, err)
			}
			return
		}
		ctx.Status(http.StatusNoContent)
	}
}

func listShopsHandler(service *services.CatalogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		shops, err := service.ListShops(ctx.Request.Context())
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, shops)
	}
}

func createShopHandler(service *services.CatalogService, adminKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !requireServiceKey(ctx, "X-Ecommerce-Admin-Key", adminKey, "catalog administration is not configured") {
			return
		}
		var req models.CreateShopRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		shop, err := service.CreateShop(ctx.Request.Context(), req)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusCreated, shop)
	}
}

func listProductsHandler(service *services.CatalogService) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		includeArchived := false
		if value := ctx.Query("include_archived"); value != "" {
			parsed, err := strconv.ParseBool(value)
			if err != nil {
				ctx.JSON(http.StatusBadRequest, gin.H{"error": "include_archived must be a boolean"})
				return
			}
			includeArchived = parsed
		}
		shopID := uuid.Nil
		if value := ctx.Query("shop_id"); value != "" {
			parsed, err := uuid.Parse(value)
			if err != nil {
				ctx.JSON(http.StatusBadRequest, gin.H{"error": "shop_id must be a UUID"})
				return
			}
			shopID = parsed
		}
		products, err := service.ListProducts(ctx.Request.Context(), shopID, ctx.Query("q"), includeArchived)
		if err != nil {
			internalError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, products)
	}
}

func createProductHandler(service *services.CatalogService, adminKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !requireServiceKey(ctx, "X-Ecommerce-Admin-Key", adminKey, "catalog administration is not configured") {
			return
		}
		var req models.CreateProductRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		product, err := service.CreateProduct(ctx.Request.Context(), req)
		if err != nil {
			if errors.Is(err, repository.ErrShopNotFound) {
				ctx.JSON(http.StatusNotFound, gin.H{"error": "shop not found"})
				return
			}
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(http.StatusCreated, product)
	}
}

func createOrderHandler(service *services.CatalogService, agentServiceKey string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !requireServiceKey(ctx, "X-Ecommerce-Agent-Service-Key", agentServiceKey, "Agent order creation is not configured") {
			return
		}
		var req models.CreateOrderRequest
		if err := ctx.ShouldBindJSON(&req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
			return
		}
		if err := validations.ValidateCreateOrderRequest(req); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		var idempotencyKey uuid.UUID
		if rawKey := strings.TrimSpace(ctx.GetHeader("Idempotency-Key")); rawKey != "" {
			parsed, parseErr := uuid.Parse(rawKey)
			if parseErr != nil || parsed == uuid.Nil {
				ctx.JSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key must be a non-empty UUID"})
				return
			}
			idempotencyKey = parsed
		}
		order, err := service.CreateOrder(ctx.Request.Context(), req, idempotencyKey)
		if err != nil {
			switch {
			case errors.Is(err, repository.ErrProductNotFound):
				ctx.JSON(http.StatusNotFound, gin.H{"error": "one or more products were not found"})
			case errors.Is(err, repository.ErrInsufficientStock):
				ctx.JSON(http.StatusConflict, gin.H{"error": "one or more products do not have enough stock"})
			case errors.Is(err, repository.ErrMixedCurrency):
				ctx.JSON(http.StatusBadRequest, gin.H{"error": "all products in an order must use the same currency"})
			case errors.Is(err, repository.ErrOrderBudgetExceeded):
				ctx.JSON(http.StatusConflict, gin.H{"error": "order total exceeds max_total_cents"})
			case errors.Is(err, repository.ErrOrderConstraintViolation):
				ctx.JSON(http.StatusConflict, gin.H{"error": "order does not satisfy the requested constraints"})
			case errors.Is(err, repository.ErrIdempotencyConflict):
				ctx.JSON(http.StatusConflict, gin.H{"code": "idempotency_key_reused", "error": "Idempotency-Key was already used for a different purchase"})
			default:
				internalError(ctx, err)
			}
			return
		}
		ctx.JSON(http.StatusCreated, order)
	}
}

func requireServiceKey(ctx *gin.Context, header, expected, unavailableMessage string) bool {
	if expected == "" {
		ctx.JSON(http.StatusServiceUnavailable, gin.H{"error": unavailableMessage})
		return false
	}
	if subtle.ConstantTimeCompare([]byte(ctx.GetHeader(header)), []byte(expected)) != 1 {
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return false
	}
	return true
}

func internalError(ctx *gin.Context, err error) {
	log.Printf("catalog request failed: %v", err)
	ctx.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}
