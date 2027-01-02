package e2e

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const defaultE2EAgentID = "22222222-2222-4222-8222-222222222222"

type api struct {
	client *http.Client
	base   string
}

func newAPI(base string) api {
	return api{client: &http.Client{Timeout: 10 * time.Second}, base: strings.TrimRight(base, "/")}
}

func (a api) call(t *testing.T, method, path string, body any, headers map[string]string, target any, wantStatus ...int) int {
	t.Helper()
	status, payload, err := a.raw(method, path, body, headers)
	if err != nil {
		t.Fatalf("call %s %s: %v", method, path, err)
	}
	accepted := false
	for _, expected := range wantStatus {
		accepted = accepted || status == expected
	}
	if !accepted {
		var details any
		_ = json.Unmarshal(payload, &details)
		t.Fatalf("%s %s returned %d, wanted %v: %#v", method, path, status, wantStatus, details)
	}
	if target != nil {
		if err := json.Unmarshal(payload, target); err != nil {
			t.Fatalf("decode %s %s response: %v", method, path, err)
		}
	}
	return status
}

func (a api) raw(method, path string, body any, headers map[string]string) (int, []byte, error) {
	var encoded *bytes.Reader
	if body == nil {
		encoded = bytes.NewReader(nil)
	} else {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, nil, fmt.Errorf("encode request: %w", err)
		}
		encoded = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, a.base+path, encoded)
	if err != nil {
		return 0, nil, fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	if method == http.MethodPost && path == "/api/v1/purchases" && req.Header.Get("Idempotency-Key") == "" {
		req.Header.Set("Idempotency-Key", newIdempotencyKey())
	}
	response, err := a.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return response.StatusCode, nil, err
	}
	return response.StatusCode, payload, nil
}

func newIdempotencyKey() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(err)
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", value[0:4], value[4:6], value[6:8], value[8:10], value[10:16])
}

func env(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func configuredValue(e2eName, composeName, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(e2eName)); value != "" {
		return value
	}
	if value := strings.TrimSpace(os.Getenv(composeName)); value != "" {
		return value
	}
	if value := strings.TrimSpace(readRepositoryEnv()[composeName]); value != "" {
		return value
	}
	return fallback
}

func readRepositoryEnv() map[string]string {
	directory, err := os.Getwd()
	if err != nil {
		return nil
	}
	for {
		composePath := filepath.Join(directory, "compose.yaml")
		if _, err := os.Stat(composePath); err == nil {
			values, _ := readDotEnv(filepath.Join(directory, ".env"))
			return values
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return nil
		}
		directory = parent
	}
}

func readDotEnv(path string) (map[string]string, error) {
	contents, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	values := make(map[string]string)
	for _, line := range strings.Split(string(contents), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) == "" {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if len(value) >= 2 && ((value[0] == '\'' && value[len(value)-1] == '\'') || (value[0] == '"' && value[len(value)-1] == '"')) {
			value = value[1 : len(value)-1]
		} else if comment := strings.Index(value, " #"); comment >= 0 {
			value = strings.TrimSpace(value[:comment])
		}
		values[key] = value
	}
	return values, nil
}

func TestCommerceJourney(t *testing.T) {
	if os.Getenv("RUN_E2E") != "1" {
		t.Skip("set RUN_E2E=1 to exercise the running Docker Compose stack")
	}

	ecommerce := newAPI(env("E2E_ECOMMERCE_URL", "http://localhost:8080"))
	provider := newAPI(env("E2E_PAYMENT_PROVIDER_URL", "http://localhost:8081"))
	agent := newAPI(env("E2E_AGENT_URL", "http://localhost:8083"))
	ecommerceAdmin := configuredValue("E2E_ECOMMERCE_ADMIN_KEY", "ECOMMERCE_ADMIN_KEY", "local-ecommerce-admin-key")
	ecommerceAgentKey := configuredValue("E2E_ECOMMERCE_AGENT_SERVICE_KEY", "ECOMMERCE_AGENT_SERVICE_KEY", "local-agent-commerce-key")
	providerAdmin := configuredValue("E2E_PAYMENT_ADMIN_KEY", "PAYMENT_ADMIN_KEY", "local-payment-admin-key")
	agentAPIKey := configuredValue("E2E_AGENT_API_KEY", "E2E_AGENT_API_KEY", "local-agent-e2e-api-key")
	agentID := configuredValue("E2E_AGENT_ID", "E2E_AGENT_ID", defaultE2EAgentID)
	if !isUUID(agentID) {
		t.Fatalf("E2E_AGENT_ID must be a UUID: %q", agentID)
	}
	mainAgentID := configuredValue("AGENT_ID", "AGENT_ID", "11111111-1111-4111-8111-111111111111")
	if strings.EqualFold(agentID, mainAgentID) {
		t.Fatal("E2E_AGENT_ID must differ from AGENT_ID so test history remains isolated")
	}

	for _, service := range []api{ecommerce, provider, agent} {
		var health map[string]any
		service.call(t, http.MethodGet, "/health", nil, nil, &health, http.StatusOK)
	}
	var demoHistory []struct {
		IsDemo bool `json:"is_demo"`
		Items  []struct {
			ProductName string `json:"product_name"`
		} `json:"items"`
	}
	agent.call(t, http.MethodGet, "/api/v1/purchase-history", nil, map[string]string{"X-Agent-API-Key": agentAPIKey}, &demoHistory, http.StatusOK)
	panPurchases, grinderPurchases := 0, 0
	for _, purchase := range demoHistory {
		if !purchase.IsDemo {
			t.Fatalf("fresh E2E Agent history includes a non-sample purchase: %#v", purchase)
		}
		for _, item := range purchase.Items {
			name := strings.ToLower(item.ProductName)
			if strings.Contains(name, "pan") || strings.Contains(name, "skillet") {
				panPurchases++
			}
			if strings.Contains(name, "coffee grinder") {
				grinderPurchases++
			}
		}
	}
	if panPurchases < 5 || grinderPurchases < 3 {
		t.Fatalf("seeded purchase history has %d pans and %d grinders, want at least 5 and 3", panPurchases, grinderPurchases)
	}

	unique := strconv.FormatInt(time.Now().UTC().UnixNano(), 10)
	var shop struct {
		ID string `json:"id"`
	}
	ecommerce.call(t, http.MethodPost, "/api/v1/shops", map[string]any{"name": "E2E Shop " + unique, "description": "Created by the commerce journey test"}, map[string]string{"X-Ecommerce-Admin-Key": ecommerceAdmin}, &shop, http.StatusCreated)
	if !isUUID(shop.ID) {
		t.Fatalf("shop id is not UUID: %q", shop.ID)
	}

	var product struct {
		ID    string `json:"id"`
		Stock int    `json:"stock"`
	}
	ecommerce.call(t, http.MethodPost, "/api/v1/products", map[string]any{"shop_id": shop.ID, "name": "E2E Test Pan " + unique, "description": "Temporary integration test product", "price_cents": 500, "currency": "USD", "stock": 30}, map[string]string{"X-Ecommerce-Admin-Key": ecommerceAdmin}, &product, http.StatusCreated)
	if !isUUID(product.ID) {
		t.Fatalf("product id is not UUID: %q", product.ID)
	}
	if product.Stock != 30 {
		t.Fatalf("new product stock = %d, want 30", product.Stock)
	}
	var stockError struct {
		Error string `json:"error"`
	}
	ecommerce.call(t, http.MethodPost, "/api/v1/orders", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 31}}}, map[string]string{"X-Ecommerce-Agent-Service-Key": ecommerceAgentKey}, &stockError, http.StatusConflict)
	if !strings.Contains(stockError.Error, "enough stock") {
		t.Fatalf("stock rejection was not clear: %#v", stockError)
	}
	assertStock(t, ecommerce, product.ID, 30)

	issueToken := func(currency string, totalLimit, paymentLimit int64, ttlSeconds ...int64) (string, string) {
		t.Helper()
		ttl := int64(3600)
		if len(ttlSeconds) > 0 {
			ttl = ttlSeconds[0]
		}
		var issued struct {
			ID    string `json:"id"`
			Token string `json:"token"`
		}
		provider.call(t, http.MethodPost, "/api/v1/agent-tokens", map[string]any{"agent_id": agentID, "currency": currency, "max_total_cents": totalLimit, "max_payment_cents": paymentLimit, "ttl_seconds": ttl}, map[string]string{"X-Payment-Admin-Key": providerAdmin}, &issued, http.StatusCreated)
		if !isUUID(issued.ID) {
			t.Fatalf("token id is not UUID: %q", issued.ID)
		}
		if issued.Token == "" {
			t.Fatal("provider returned an empty one-time token")
		}
		return issued.ID, issued.Token
	}

	purchaseTokenID, purchaseToken := issueToken("USD", 20000, 10000)
	var purchased struct {
		Order struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Total  int64  `json:"total_cents"`
		} `json:"order"`
		Payment struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"payment"`
	}
	purchaseBody := map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 2}}, "currency": "USD"}
	purchaseKey := newIdempotencyKey()
	purchaseHeaders := map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": purchaseToken, "Idempotency-Key": purchaseKey}
	agent.call(t, http.MethodPost, "/api/v1/purchases", purchaseBody, purchaseHeaders, &purchased, http.StatusOK, http.StatusCreated)
	var repeatedPurchase struct {
		Order struct {
			ID string `json:"id"`
		} `json:"order"`
		Payment struct {
			ID string `json:"id"`
		} `json:"payment"`
	}
	agent.call(t, http.MethodPost, "/api/v1/purchases", purchaseBody, purchaseHeaders, &repeatedPurchase, http.StatusCreated)
	if repeatedPurchase.Order.ID != purchased.Order.ID || repeatedPurchase.Payment.ID != purchased.Payment.ID {
		t.Fatalf("idempotent retry returned a different order/payment: first=%#v retry=%#v", purchased, repeatedPurchase)
	}
	var tokenSummaries []struct {
		ID         string `json:"id"`
		SpentCents int64  `json:"spent_cents"`
	}
	provider.call(t, http.MethodGet, "/api/v1/agent-tokens", nil, map[string]string{"X-Payment-Admin-Key": providerAdmin}, &tokenSummaries, http.StatusOK)
	foundPurchaseToken := false
	for _, token := range tokenSummaries {
		if token.ID == purchaseTokenID {
			foundPurchaseToken = true
			if token.SpentCents != 1000 {
				t.Fatalf("payment-token spend after retry = %d cents, want one 1000-cent charge", token.SpentCents)
			}
		}
	}
	if !foundPurchaseToken {
		t.Fatalf("purchase token %s was not listed", purchaseTokenID)
	}
	conflictBody := map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 1}}, "currency": "USD"}
	agent.call(t, http.MethodPost, "/api/v1/purchases", conflictBody, purchaseHeaders, nil, http.StatusConflict)
	providerConflictStatus, providerConflict, providerErr := provider.raw(http.MethodPost, "/api/v1/payments", map[string]any{"order_id": purchased.Order.ID, "amount_cents": 500, "currency": "USD"}, map[string]string{"Authorization": "Bearer " + purchaseToken, "Idempotency-Key": purchaseKey})
	if providerErr != nil {
		t.Fatalf("provider idempotency conflict request: %v", providerErr)
	}
	var providerConflictBody map[string]any
	_ = json.Unmarshal(providerConflict, &providerConflictBody)
	if code, _ := providerConflictBody["code"].(string); providerConflictStatus != http.StatusConflict || code != "idempotency_key_reused" {
		t.Fatalf("provider idempotency mismatch = status %d body=%s", providerConflictStatus, providerConflict)
	}
	if purchased.Order.ID == "" || purchased.Payment.ID == "" || purchased.Payment.Status != "succeeded" {
		t.Fatalf("purchase was not confirmed: %#v", purchased)
	}
	if purchased.Order.Total != 1000 {
		t.Fatalf("purchase total = %d, want 1000", purchased.Order.Total)
	}
	var trackedOrder map[string]any
	ecommerce.call(t, http.MethodGet, "/api/v1/order-tracking/"+purchased.Order.ID, nil, nil, &trackedOrder, http.StatusOK)
	if trackedOrder["id"] != purchased.Order.ID || trackedOrder["status"] != "paid" {
		t.Fatalf("public order tracking returned unexpected order: %#v", trackedOrder)
	}
	for _, internalField := range []string{"payment_reference", "product_id", "shop_id"} {
		if _, exposed := trackedOrder[internalField]; exposed {
			t.Fatalf("public order tracking exposed internal field %q: %#v", internalField, trackedOrder)
		}
	}
	time.Sleep(10 * time.Millisecond)
	var secondPurchase struct {
		Order struct {
			ID string `json:"id"`
		} `json:"order"`
	}
	agent.call(t, http.MethodPost, "/api/v1/purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 1}}, "currency": "USD"}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": purchaseToken}, &secondPurchase, http.StatusCreated)
	var history []struct {
		OrderID string `json:"order_id"`
	}
	agent.call(t, http.MethodGet, "/api/v1/purchase-history", nil, map[string]string{"X-Agent-API-Key": agentAPIKey}, &history, http.StatusOK)
	if !containsOrder(history, purchased.Order.ID) {
		t.Fatalf("purchase history did not include order %s", purchased.Order.ID)
	}
	if len(history) < 2 || history[0].OrderID != secondPurchase.Order.ID {
		t.Fatalf("purchase history is not newest first: %#v", history)
	}
	assertStock(t, ecommerce, product.ID, 27)

	_, limitedToken := issueToken("USD", 600, 600)
	var rejected struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	agent.call(t, http.MethodPost, "/api/v1/purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 2}}, "currency": "USD"}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": limitedToken}, &rejected, http.StatusForbidden)
	if rejected.Code != "payment_per_payment_limit" || !strings.Contains(rejected.Error, "per-payment limit") {
		t.Fatalf("limit response was not actionable: %#v", rejected)
	}
	assertStock(t, ecommerce, product.ID, 27)

	totalTokenID, totalToken := issueToken("USD", 500, 500)
	var firstBudgetPurchase struct {
		Order struct {
			ID string `json:"id"`
		} `json:"order"`
	}
	agent.call(t, http.MethodPost, "/api/v1/purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 1}}, "currency": "USD"}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": totalToken}, &firstBudgetPurchase, http.StatusCreated)
	agent.call(t, http.MethodPost, "/api/v1/purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 1}}, "currency": "USD"}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": totalToken}, &rejected, http.StatusForbidden)
	if rejected.Code != "payment_total_limit" || !strings.Contains(rejected.Error, "remaining budget") {
		t.Fatalf("total limit response was not actionable: %#v", rejected)
	}
	assertStock(t, ecommerce, product.ID, 26)

	_, currencyToken := issueToken("EUR", 1000, 1000)
	agent.call(t, http.MethodPost, "/api/v1/purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 1}}, "currency": "USD"}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": currencyToken}, &rejected, http.StatusForbidden)
	if rejected.Code != "payment_currency_mismatch" {
		t.Fatalf("currency mismatch response = %#v", rejected)
	}
	assertStock(t, ecommerce, product.ID, 26)

	concurrentTokenID, concurrentToken := issueToken("USD", 500, 500)
	type concurrentResult struct {
		status  int
		payload []byte
		err     error
	}
	results := make(chan concurrentResult, 2)
	for range 2 {
		go func() {
			status, payload, err := agent.raw(http.MethodPost, "/api/v1/purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 1}}, "currency": "USD"}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": concurrentToken})
			results <- concurrentResult{status: status, payload: payload, err: err}
		}()
	}
	succeeded, overBudget := 0, 0
	for range 2 {
		result := <-results
		if result.err != nil {
			t.Fatalf("concurrent purchase request failed: %v", result.err)
		}
		switch result.status {
		case http.StatusCreated:
			var purchase struct {
				Payment struct {
					Status string `json:"status"`
				} `json:"payment"`
			}
			if err := json.Unmarshal(result.payload, &purchase); err != nil || purchase.Payment.Status != "succeeded" {
				t.Fatalf("concurrent success response invalid: %s (%v)", result.payload, err)
			}
			succeeded++
		case http.StatusForbidden:
			var failure struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(result.payload, &failure); err != nil || failure.Code != "payment_total_limit" {
				t.Fatalf("concurrent rejection response invalid: %s (%v)", result.payload, err)
			}
			overBudget++
		default:
			t.Fatalf("concurrent purchase returned unexpected status %d: %s", result.status, result.payload)
		}
	}
	if succeeded != 1 || overBudget != 1 {
		t.Fatalf("atomic budget result: succeeded=%d overBudget=%d; want one of each", succeeded, overBudget)
	}
	assertStock(t, ecommerce, product.ID, 25)

	_, schedulePerPaymentToken := issueToken("USD", 2000, 500)
	var scheduleRejected struct {
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	agent.call(t, http.MethodPost, "/api/v1/scheduled-purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 2}}, "currency": "USD", "scheduled_at": time.Now().Add(24 * time.Hour).UTC()}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": schedulePerPaymentToken}, &scheduleRejected, http.StatusForbidden)
	if scheduleRejected.Code != "payment_per_payment_limit" {
		t.Fatalf("scheduled per-payment limit response = %#v", scheduleRejected)
	}
	assertStock(t, ecommerce, product.ID, 25)

	remainingBudgetTokenID, remainingBudgetToken := issueToken("USD", 1000, 1000)
	var budgetSchedule struct {
		Payment struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"payment"`
	}
	agent.call(t, http.MethodPost, "/api/v1/scheduled-purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 1}}, "currency": "USD", "scheduled_at": time.Now().Add(24 * time.Hour).UTC()}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": remainingBudgetToken}, &budgetSchedule, http.StatusCreated)
	if budgetSchedule.Payment.ID == "" || budgetSchedule.Payment.Status != "scheduled" {
		t.Fatalf("first budget schedule was not created: %#v", budgetSchedule)
	}
	agent.call(t, http.MethodPost, "/api/v1/scheduled-purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 2}}, "currency": "USD", "scheduled_at": time.Now().Add(48 * time.Hour).UTC()}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": remainingBudgetToken}, &scheduleRejected, http.StatusForbidden)
	if scheduleRejected.Code != "payment_total_limit" {
		t.Fatalf("scheduled remaining-budget response = %#v", scheduleRejected)
	}
	assertStock(t, ecommerce, product.ID, 24)
	var budgetScheduleCancelled struct {
		Payment struct {
			Status string `json:"status"`
		} `json:"payment"`
	}
	agent.call(t, http.MethodDelete, "/api/v1/scheduled-purchases/"+budgetSchedule.Payment.ID, nil, map[string]string{"X-Agent-API-Key": agentAPIKey}, &budgetScheduleCancelled, http.StatusOK)
	if budgetScheduleCancelled.Payment.Status != "cancelled" {
		t.Fatalf("budget schedule cancellation returned %q", budgetScheduleCancelled.Payment.Status)
	}
	assertStock(t, ecommerce, product.ID, 25)

	_, cancelToken := issueToken("USD", 20000, 10000)
	var scheduled struct {
		Order struct {
			ID string `json:"id"`
		} `json:"order"`
		Payment struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"payment"`
	}
	agent.call(t, http.MethodPost, "/api/v1/scheduled-purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 3}}, "currency": "USD", "scheduled_at": time.Now().Add(24 * time.Hour).UTC()}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": cancelToken}, &scheduled, http.StatusCreated, http.StatusOK)
	if scheduled.Payment.ID == "" || scheduled.Payment.Status != "scheduled" {
		t.Fatalf("schedule was not created: %#v", scheduled)
	}
	var laterSchedule struct {
		Payment struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"payment"`
	}
	agent.call(t, http.MethodPost, "/api/v1/scheduled-purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 2}}, "currency": "USD", "scheduled_at": time.Now().Add(48 * time.Hour).UTC()}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": cancelToken}, &laterSchedule, http.StatusCreated)
	var schedules []struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	agent.call(t, http.MethodGet, "/api/v1/scheduled-purchases", nil, map[string]string{"X-Agent-API-Key": agentAPIKey}, &schedules, http.StatusOK)
	if indexOfSchedule(schedules, scheduled.Payment.ID) < 0 || indexOfSchedule(schedules, scheduled.Payment.ID) >= indexOfSchedule(schedules, laterSchedule.Payment.ID) {
		t.Fatalf("active schedules are not shown by next due time first: %#v", schedules)
	}
	assertStock(t, ecommerce, product.ID, 20)
	var cancelled struct {
		Payment struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"payment"`
		StockUpdates []struct {
			ProductID string `json:"product_id"`
			Stock     int    `json:"stock"`
		} `json:"stock_updates"`
	}
	agent.call(t, http.MethodDelete, "/api/v1/scheduled-purchases/"+scheduled.Payment.ID, nil, map[string]string{"X-Agent-API-Key": agentAPIKey}, &cancelled, http.StatusOK)
	if cancelled.Payment.Status != "cancelled" {
		t.Fatalf("cancel returned status %q, want cancelled", cancelled.Payment.Status)
	}
	assertStock(t, ecommerce, product.ID, 23)
	var repeatedCancel struct {
		Payment struct {
			Status string `json:"status"`
		} `json:"payment"`
	}
	agent.call(t, http.MethodDelete, "/api/v1/scheduled-purchases/"+scheduled.Payment.ID, nil, map[string]string{"X-Agent-API-Key": agentAPIKey}, &repeatedCancel, http.StatusOK)
	if repeatedCancel.Payment.Status != "cancelled" {
		t.Fatalf("repeat cancellation status = %q", repeatedCancel.Payment.Status)
	}
	assertStock(t, ecommerce, product.ID, 23)
	var cancelledLater struct {
		Payment struct {
			Status string `json:"status"`
		} `json:"payment"`
	}
	agent.call(t, http.MethodDelete, "/api/v1/scheduled-purchases/"+laterSchedule.Payment.ID, nil, map[string]string{"X-Agent-API-Key": agentAPIKey}, &cancelledLater, http.StatusOK)
	if cancelledLater.Payment.Status != "cancelled" {
		t.Fatalf("second cancel returned %q", cancelledLater.Payment.Status)
	}
	assertStock(t, ecommerce, product.ID, 25)

	_, shortLivedToken := issueToken("USD", 20000, 10000, 60)
	var expirySchedule struct {
		Payment struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"payment"`
	}
	agent.call(t, http.MethodPost, "/api/v1/scheduled-purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 1}}, "currency": "USD", "scheduled_at": time.Now().Add(65 * time.Second).UTC()}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": shortLivedToken}, &expirySchedule, http.StatusCreated)
	if expirySchedule.Payment.ID == "" || expirySchedule.Payment.Status != "scheduled" {
		t.Fatalf("short-lived-token schedule was not created: %#v", expirySchedule)
	}
	deadline := time.Now().Add(100 * time.Second)
	for time.Now().Before(deadline) {
		var status struct {
			Status string `json:"status"`
		}
		agent.call(t, http.MethodGet, "/api/v1/scheduled-purchases/"+expirySchedule.Payment.ID, nil, map[string]string{"X-Agent-API-Key": agentAPIKey}, &status, http.StatusOK)
		if status.Status == "succeeded" {
			break
		}
		if status.Status == "cancelled" || status.Status == "failed" {
			t.Fatalf("authorized schedule ended as %q after its token expired", status.Status)
		}
		time.Sleep(time.Second)
	}
	var expiryScheduleFinal struct {
		Status string `json:"status"`
	}
	agent.call(t, http.MethodGet, "/api/v1/scheduled-purchases/"+expirySchedule.Payment.ID, nil, map[string]string{"X-Agent-API-Key": agentAPIKey}, &expiryScheduleFinal, http.StatusOK)
	if expiryScheduleFinal.Status != "succeeded" {
		t.Fatalf("authorized schedule ended as %q after its token expired", expiryScheduleFinal.Status)
	}

	tokenID, revokeToken := issueToken("USD", 20000, 10000)
	var revokedSchedule struct {
		Order struct {
			ID string `json:"id"`
		} `json:"order"`
		Payment struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"payment"`
	}
	agent.call(t, http.MethodPost, "/api/v1/scheduled-purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 4}}, "currency": "USD", "scheduled_at": time.Now().Add(48 * time.Hour).UTC()}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": revokeToken}, &revokedSchedule, http.StatusCreated, http.StatusOK)
	assertStock(t, ecommerce, product.ID, 20)
	provider.call(t, http.MethodDelete, "/api/v1/agent-tokens/"+tokenID, nil, map[string]string{"X-Payment-Admin-Key": providerAdmin}, nil, http.StatusNoContent)
	provider.call(t, http.MethodDelete, "/api/v1/agent-tokens/"+tokenID, nil, map[string]string{"X-Payment-Admin-Key": providerAdmin}, nil, http.StatusNoContent)
	var scheduleStatus struct {
		Status string `json:"status"`
	}
	agent.call(t, http.MethodGet, "/api/v1/scheduled-purchases/"+revokedSchedule.Payment.ID, nil, map[string]string{"X-Agent-API-Key": agentAPIKey}, &scheduleStatus, http.StatusOK)
	if scheduleStatus.Status != "cancelled" {
		t.Fatalf("revoked token left schedule status %q, want cancelled", scheduleStatus.Status)
	}
	assertStock(t, ecommerce, product.ID, 24)
	agent.call(t, http.MethodPost, "/api/v1/purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 1}}, "currency": "USD"}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": revokeToken}, &rejected, http.StatusUnauthorized)
	if rejected.Code != "agent_token_invalid" {
		t.Fatalf("revoked-token response = %#v", rejected)
	}
	assertStock(t, ecommerce, product.ID, 24)
	agent.call(t, http.MethodPost, "/api/v1/scheduled-purchases", map[string]any{"items": []any{map[string]any{"product_id": product.ID, "quantity": 1}}, "currency": "USD", "scheduled_at": time.Now().Add(24 * time.Hour).UTC()}, map[string]string{"X-Agent-API-Key": agentAPIKey, "X-Payment-Agent-Token": revokeToken}, &scheduleRejected, http.StatusUnauthorized)
	if scheduleRejected.Code != "agent_token_invalid" {
		t.Fatalf("revoked-token schedule response = %#v", scheduleRejected)
	}
	assertStock(t, ecommerce, product.ID, 24)
	var tokens []struct {
		ID         string `json:"id"`
		Status     string `json:"status"`
		SpentCents int64  `json:"spent_cents"`
	}
	provider.call(t, http.MethodGet, "/api/v1/agent-tokens", nil, map[string]string{"X-Payment-Admin-Key": providerAdmin}, &tokens, http.StatusOK)
	foundRevoked := false
	foundSpent := false
	foundReleasedScheduleBudget := false
	foundConcurrentSpent := false
	for _, token := range tokens {
		if token.ID == tokenID {
			foundRevoked = token.Status == "revoked" && token.SpentCents == 0
		}
		if token.ID == totalTokenID {
			foundSpent = token.Status == "exhausted" && token.SpentCents == 500
		}
		if token.ID == remainingBudgetTokenID {
			foundReleasedScheduleBudget = token.Status == "active" && token.SpentCents == 0
		}
		if token.ID == concurrentTokenID {
			foundConcurrentSpent = token.Status == "exhausted" && token.SpentCents == 500
		}
	}
	if !foundRevoked {
		t.Fatalf("revoked token %s was not listed as revoked with released spend", tokenID)
	}
	if !foundSpent {
		t.Fatalf("spent token %s was not listed with the expected budget", totalTokenID)
	}
	if !foundReleasedScheduleBudget {
		t.Fatalf("cancelled schedule did not release token %s budget", remainingBudgetTokenID)
	}
	if !foundConcurrentSpent {
		t.Fatalf("concurrent requests exceeded token %s budget", concurrentTokenID)
	}
}

func containsOrder(entries []struct {
	OrderID string `json:"order_id"`
}, orderID string) bool {
	for _, entry := range entries {
		if entry.OrderID == orderID {
			return true
		}
	}
	return false
}

func indexOfSchedule(entries []struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}, id string) int {
	for index, entry := range entries {
		if entry.ID == id {
			return index
		}
	}
	return -1
}

func assertStock(t *testing.T, ecommerce api, productID string, want int) {
	t.Helper()
	var product struct {
		Stock int `json:"stock"`
	}
	ecommerce.call(t, http.MethodGet, "/api/v1/products/"+productID, nil, nil, &product, http.StatusOK)
	if product.Stock != want {
		t.Fatalf("product %s stock = %d, want %d", productID, product.Stock, want)
	}
}

func isUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, char := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if char != '-' {
				return false
			}
			continue
		}
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return false
		}
	}
	return true
}
