package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestProtectedPaymentRoutesRejectMissingCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterTokenRoutes(router, nil, "admin-secret")
	RegisterPaymentRoutes(router, nil, "internal-secret")
	tests := []struct{ name, method, path, header string }{
		{"create token", http.MethodPost, "/api/v1/agent-tokens", "X-Payment-Admin-Key"},
		{"list tokens", http.MethodGet, "/api/v1/agent-tokens", "X-Payment-Admin-Key"},
		{"revoke token", http.MethodDelete, "/api/v1/agent-tokens/11111111-1111-4111-8111-111111111111", "X-Payment-Admin-Key"},
		{"create payment", http.MethodPost, "/api/v1/payments", "Authorization"},
		{"schedule payment", http.MethodPost, "/api/v1/scheduled-payments", "Authorization"},
		{"get payment", http.MethodGet, "/api/v1/internal/payments/11111111-1111-4111-8111-111111111111", "X-Payment-Provider-Service-Key"},
		{"list schedules", http.MethodGet, "/api/v1/internal/agents/11111111-1111-4111-8111-111111111111/scheduled-payments", "X-Payment-Provider-Service-Key"},
		{"cancel schedule", http.MethodDelete, "/api/v1/internal/agents/11111111-1111-4111-8111-111111111111/scheduled-payments/11111111-1111-4111-8111-111111111111", "X-Payment-Provider-Service-Key"},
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

func TestCreatePaymentRequiresIdempotencyKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterPaymentRoutes(router, nil, "internal-secret")
	request := httptest.NewRequest(http.MethodPost, "/api/v1/payments", strings.NewReader(`{"order_id":"11111111-1111-4111-8111-111111111111","amount_cents":100,"currency":"USD"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer test-token")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "idempotency_key_required") {
		t.Fatalf("status/body = %d %s", response.Code, response.Body.String())
	}
}
