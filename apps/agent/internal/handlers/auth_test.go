package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestProtectedAgentRoutesRejectMissingOrWrongKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router, nil, "agent-secret")
	tests := []struct{ name, method, path string }{
		{"purchase", http.MethodPost, "/api/v1/purchases"},
		{"schedule purchase", http.MethodPost, "/api/v1/scheduled-purchases"},
		{"purchase history", http.MethodGet, "/api/v1/purchase-history"},
		{"list schedules", http.MethodGet, "/api/v1/scheduled-purchases"},
		{"get schedule", http.MethodGet, "/api/v1/scheduled-purchases/11111111-1111-4111-8111-111111111111"},
		{"cancel schedule", http.MethodDelete, "/api/v1/scheduled-purchases/11111111-1111-4111-8111-111111111111"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, key := range []string{"", "wrong-key"} {
				request := httptest.NewRequest(tt.method, tt.path, nil)
				request.Header.Set("X-Agent-API-Key", key)
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				if response.Code != http.StatusUnauthorized {
					t.Fatalf("key %q: status = %d, want %d; body=%s", key, response.Code, http.StatusUnauthorized, response.Body.String())
				}
			}
		})
	}
}
