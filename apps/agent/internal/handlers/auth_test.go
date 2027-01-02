package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestProtectedAgentRoutesRejectMissingOrWrongKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router, nil, "agent-secret")
	tests := []struct{ name, method, path string }{
		{"LLM search and comparison", http.MethodPost, "/api/v1/search"},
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

func TestSearchRequiresAgentKeyBeforeCallingLLM(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router, nil, "agent-secret")
	for _, key := range []string{"", "wrong-key"} {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/search", strings.NewReader(`{"request":"Compare kitchen pans"}`))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Agent-API-Key", key)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("key %q: status = %d, want %d; body=%s", key, response.Code, http.StatusUnauthorized, response.Body.String())
		}
		if !strings.Contains(response.Body.String(), "before searching or comparing") {
			t.Fatalf("key %q: response did not explain the requirement: %s", key, response.Body.String())
		}
	}
}

func TestSearchRejectsWhenAgentKeyIsNotConfigured(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router, nil, "")
	request := httptest.NewRequest(http.MethodPost, "/api/v1/search", strings.NewReader(`{"request":"Find a pan"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusServiceUnavailable, response.Body.String())
	}
}

func TestPurchaseRequiresIdempotencyKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterRoutes(router, nil, "agent-secret")
	request := httptest.NewRequest(http.MethodPost, "/api/v1/purchases", strings.NewReader(`{"items":[{"product_id":"11111111-1111-4111-8111-111111111111","quantity":1}]}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Agent-API-Key", "agent-secret")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "idempotency_key_required") {
		t.Fatalf("status/body = %d %s", response.Code, response.Body.String())
	}
}

func TestConfigReportsOpenAIKeyStatusWithoutExposingKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterConfigRoute(router, false)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/config", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if configured, ok := payload["openai_api_key_configured"].(bool); !ok || configured {
		t.Fatalf("OpenAI configuration status = %#v, want false", payload["openai_api_key_configured"])
	}
	if len(payload) != 1 {
		t.Fatalf("config response contains unexpected fields: %#v", payload)
	}
}
