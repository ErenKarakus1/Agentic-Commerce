package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestProtectedCatalogRoutesRejectMissingKeys(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterCatalogRoutes(router, nil, "payment-secret", "admin-secret", "agent-secret")
	tests := []struct{ name, method, path, header string }{
		{"create shop", http.MethodPost, "/api/v1/shops", "X-Ecommerce-Admin-Key"},
		{"create product", http.MethodPost, "/api/v1/products", "X-Ecommerce-Admin-Key"},
		{"update product", http.MethodPut, "/api/v1/products/11111111-1111-4111-8111-111111111111", "X-Ecommerce-Admin-Key"},
		{"archive product", http.MethodDelete, "/api/v1/products/11111111-1111-4111-8111-111111111111", "X-Ecommerce-Admin-Key"},
		{"create order", http.MethodPost, "/api/v1/orders", "X-Ecommerce-Agent-Service-Key"},
		{"get order", http.MethodGet, "/api/v1/orders/11111111-1111-4111-8111-111111111111", "X-Ecommerce-Agent-Service-Key"},
		{"confirm payment", http.MethodPost, "/api/v1/internal/orders/11111111-1111-4111-8111-111111111111/payment-confirmation", "X-Payment-Service-Key"},
		{"cancel payment", http.MethodPost, "/api/v1/internal/orders/11111111-1111-4111-8111-111111111111/payment-cancellation", "X-Payment-Service-Key"},
		{"fail payment", http.MethodPost, "/api/v1/internal/orders/11111111-1111-4111-8111-111111111111/payment-failure", "X-Ecommerce-Agent-Service-Key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(tt.method, tt.path, nil)
			request.Header.Set(tt.header, "wrong-key")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusUnauthorized, response.Body.String())
			}
		})
	}
}

func TestCreateOrderRejectsMalformedIdempotencyKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterCatalogRoutes(router, nil, "payment-secret", "admin-secret", "agent-secret")
	request := httptest.NewRequest(http.MethodPost, "/api/v1/orders", strings.NewReader(`{"items":[{"product_id":"11111111-1111-4111-8111-111111111111","quantity":1}]}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Ecommerce-Agent-Service-Key", "agent-secret")
	request.Header.Set("Idempotency-Key", "not-a-uuid")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "Idempotency-Key") {
		t.Fatalf("status/body = %d %s", response.Code, response.Body.String())
	}
}

func TestPublicOrderTrackingDoesNotRequireAgentServiceKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterCatalogRoutes(router, nil, "payment-secret", "admin-secret", "agent-secret")
	request := httptest.NewRequest(http.MethodGet, "/api/v1/order-tracking/not-a-uuid", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusBadRequest, response.Body.String())
	}
}
