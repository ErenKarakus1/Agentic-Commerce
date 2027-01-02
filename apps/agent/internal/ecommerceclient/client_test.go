package ecommerceclient

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

func TestReadErrorMapsEcommerceFailures(t *testing.T) {
	tests := []struct{ body, wantCode string }{
		{`{"error":"one or more products do not have enough stock"}`, "product_out_of_stock"},
		{`{"error":"order total exceeds max_total_cents"}`, "order_budget_exceeded"},
		{`{"error":"order does not satisfy the requested constraints"}`, "order_constraints_not_met"},
		{`{"error":"one or more products were not found"}`, "product_unavailable"},
		{`{"error":"other failure"}`, "order_creation_failed"},
		{"not json", "order_creation_failed"},
	}
	for _, tt := range tests {
		t.Run(tt.wantCode, func(t *testing.T) {
			err := readError(&http.Response{StatusCode: http.StatusConflict, Body: io.NopCloser(strings.NewReader(tt.body))})
			got, ok := err.(*Error)
			if !ok || got.Code != tt.wantCode || got.StatusCode != http.StatusConflict {
				t.Fatalf("error = %#v", err)
			}
		})
	}
}

func TestClientCreateOrderUsesAgentServiceKey(t *testing.T) {
	var gotKey string
	var gotPath string
	var gotIdempotencyKey string
	orderID := uuid.New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotPath, gotIdempotencyKey = r.Header.Get("X-Ecommerce-Agent-Service-Key"), r.URL.Path, r.Header.Get("Idempotency-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":%q,"status":"pending_payment","currency":"USD","total_cents":250,"items":[]}`, orderID.String())
	}))
	defer server.Close()
	client := New(server.URL+"/", "agent-secret")
	idempotencyKey := uuid.New()
	order, err := client.CreateOrder(context.Background(), models.CreatePurchaseRequest{Items: []models.CreatePurchaseItemRequest{{ProductID: uuid.New(), Quantity: 1}}}, idempotencyKey)
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != "agent-secret" || gotPath != "/api/v1/orders" || gotIdempotencyKey != idempotencyKey.String() {
		t.Fatalf("request key/path/idempotency = %q %q %q", gotKey, gotPath, gotIdempotencyKey)
	}
	if order.ID != orderID {
		t.Fatalf("order id = %s, want %s", order.ID, orderID)
	}
}

func TestClientCreateOrderOmitsEmptyIdempotencyKey(t *testing.T) {
	var gotIdempotencyKey string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIdempotencyKey = r.Header.Get("Idempotency-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"11111111-1111-4111-8111-111111111111","status":"pending_payment","currency":"USD","total_cents":100,"items":[]}`))
	}))
	defer server.Close()
	_, err := New(server.URL, "agent-secret").CreateOrder(context.Background(), models.CreatePurchaseRequest{Items: []models.CreatePurchaseItemRequest{{ProductID: uuid.New(), Quantity: 1}}}, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if gotIdempotencyKey != "" {
		t.Fatalf("Idempotency-Key = %q, want omitted", gotIdempotencyKey)
	}
}

func TestClientGetOrderUsesAgentServiceKey(t *testing.T) {
	var gotKey string
	var gotPath string
	orderID := uuid.New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotPath = r.Header.Get("X-Ecommerce-Agent-Service-Key"), r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"id":%q,"status":"pending_payment","currency":"USD","total_cents":250,"items":[]}`, orderID.String())
	}))
	defer server.Close()

	order, err := New(server.URL, "agent-secret").GetOrder(context.Background(), orderID)
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != "agent-secret" || gotPath != "/api/v1/orders/"+orderID.String() {
		t.Fatalf("request key/path = %q %q", gotKey, gotPath)
	}
	if order.ID != orderID {
		t.Fatalf("order id = %s, want %s", order.ID, orderID)
	}
}

func TestSearchProductsEncodesQueryAndShop(t *testing.T) {
	shopID := uuid.New()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "carbon pan" || r.URL.Query().Get("shop_id") != shopID.String() {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte("[]"))
	}))
	defer server.Close()
	products, err := New(server.URL, "").SearchProducts(context.Background(), "carbon pan", &shopID)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 0 {
		t.Fatalf("products = %#v", products)
	}
}

func TestReadErrorUsesSafeFallback(t *testing.T) {
	err := readError(&http.Response{StatusCode: http.StatusBadGateway, Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 5000)))})
	got := err.(*Error)
	if !strings.Contains(got.Message, "HTTP 502") {
		t.Fatalf("fallback message = %q", got.Message)
	}
}
