package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func fakeParser(response string, status int, inspect func(*http.Request)) *OpenAIParser {
	return &OpenAIParser{apiKey: "test-key", model: "test-model", client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if inspect != nil {
			inspect(request)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(response)), Header: make(http.Header)}, nil
	})}}
}

func TestParseProductRequestNormalizesStructuredOutput(t *testing.T) {
	response := `{"status":"completed","output":[{"content":[{"type":"output_text","text":"{\"intent\":\"compare\",\"quantity\":0,\"scheduled_at\":null,\"search_terms\":[\" pan \"],\"min_price_cents\":null,\"max_price_cents\":null,\"max_total_cents\":null,\"currency\":\" usd \",\"shop_name\":\" Shop \",\"in_stock_only\":true,\"sort_by\":\"relevance\"}"}]}]}`
	called := false
	parser := fakeParser(response, http.StatusOK, func(request *http.Request) {
		called = true
		if request.URL.String() != "https://api.openai.com/v1/responses" {
			t.Errorf("request URL = %s", request.URL)
		}
		if request.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("authorization header was not set")
		}
		var body struct {
			Model string `json:"model"`
			Input []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"input"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Errorf("decode OpenAI request: %v", err)
			return
		}
		if body.Model != "test-model" {
			t.Errorf("model = %q", body.Model)
		}
		if len(body.Input) != 2 || !strings.Contains(body.Input[1].Content, "Purchased at 2025-05-20T12:30:00Z: Carbon Pan (quantity 2, unit price USD 4400 cents)") {
			t.Errorf("history was not included as context: %#v", body.Input)
		}
	})
	history := []models.PurchaseHistoryEntry{{
		PurchasedAt: time.Date(2025, time.May, 20, 12, 30, 0, 0, time.UTC),
		Currency:    "USD",
		Items:       []models.OrderItem{{ProductName: "Carbon Pan", Quantity: 2, UnitPriceCents: 4400}},
	}}
	criteria, err := parser.ParseProductRequest(context.Background(), "compare pans", history)
	if err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("expected OpenAI request")
	}
	if criteria.Intent != "compare" || criteria.Quantity != 1 || len(criteria.SearchTerms) != 1 || criteria.SearchTerms[0] != "pan" {
		t.Fatalf("unexpected parsed criteria: %#v", criteria)
	}
	if criteria.Currency == nil || *criteria.Currency != "USD" || criteria.ShopName == nil || *criteria.ShopName != "Shop" {
		t.Fatalf("expected normalized optional fields, got %#v", criteria)
	}
}

func TestParseProductRequestRecognizesHistoryListingLimit(t *testing.T) {
	response := `{"status":"completed","output":[{"content":[{"type":"output_text","text":"{\"intent\":\"history\",\"quantity\":5,\"scheduled_at\":null,\"search_terms\":[\"pan\"],\"min_price_cents\":null,\"max_price_cents\":null,\"max_total_cents\":null,\"currency\":null,\"shop_name\":null,\"in_stock_only\":false,\"sort_by\":\"relevance\"}"}]}]}`
	parser := fakeParser(response, http.StatusOK, nil)
	criteria, err := parser.ParseProductRequest(context.Background(), "List the last 5 pans I bought", nil)
	if err != nil {
		t.Fatal(err)
	}
	if criteria.Intent != "history" || criteria.Quantity != 5 || len(criteria.SearchTerms) != 1 || criteria.SearchTerms[0] != "pan" {
		t.Fatalf("history listing criteria = %#v", criteria)
	}
}

func TestHistoryContextLabelsSamplePurchases(t *testing.T) {
	history := []models.PurchaseHistoryEntry{{
		IsDemo: true, PurchasedAt: time.Date(2025, time.May, 20, 12, 30, 0, 0, time.UTC),
		Currency: "USD", Items: []models.OrderItem{{ProductName: "Carbon Pan", Quantity: 1, UnitPriceCents: 4200}},
	}}
	context := requestWithHistoryContext("Buy the same pan I bought last time", history)
	if !strings.Contains(context, "sample purchase, not a completed real payment") {
		t.Fatalf("sample history was not labeled for the LLM: %q", context)
	}
	if !strings.Contains(context, "Carbon Pan (quantity 1, unit price USD 4200 cents)") {
		t.Fatalf("sample product details were not retained: %q", context)
	}
}

func TestParseProductRequestKeepsSeparatePurchaseItemsAndQuantities(t *testing.T) {
	response := `{"status":"completed","output":[{"content":[{"type":"output_text","text":"{\"intent\":\"purchase\",\"quantity\":3,\"scheduled_at\":null,\"search_terms\":[\"Juniper Brass Desk Lamp\",\"10-Inch Cast Iron Skillet\"],\"requested_items\":[{\"search_term\":\"Juniper Brass Desk Lamp\",\"quantity\":2},{\"search_term\":\"10-Inch Cast Iron Skillet\",\"quantity\":1}],\"min_price_cents\":null,\"max_price_cents\":null,\"max_total_cents\":null,\"currency\":null,\"shop_name\":null,\"in_stock_only\":false,\"sort_by\":\"relevance\"}"}]}]}`
	criteria, err := fakeParser(response, http.StatusOK, nil).ParseProductRequest(context.Background(), "buy 2 Juniper Brass Desk Lamps and 1 cast iron skillet", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(criteria.RequestedItems) != 2 {
		t.Fatalf("requested items = %#v, want two separate items", criteria.RequestedItems)
	}
	want := []models.RequestedSearchItem{{SearchTerm: "Juniper Brass Desk Lamp", Quantity: 2}, {SearchTerm: "10-Inch Cast Iron Skillet", Quantity: 1}}
	for i := range want {
		if criteria.RequestedItems[i] != want[i] {
			t.Fatalf("requested item %d = %#v, want %#v", i, criteria.RequestedItems[i], want[i])
		}
	}
}

func TestParseProductRequestFailures(t *testing.T) {
	tests := []struct {
		name, response string
		status         int
		want           string
	}{
		{"provider error", `{"error":"bad key"}`, http.StatusUnauthorized, "OpenAI returned HTTP 401"},
		{"invalid envelope", "not json", http.StatusOK, "decode OpenAI response"},
		{"unfinished response", `{"status":"in_progress","output":[]}`, http.StatusOK, `status is "in_progress"`},
		{"refusal", `{"status":"completed","output":[{"content":[{"type":"refusal","refusal":"cannot"}]}]}`, http.StatusOK, ErrRefusal.Error()},
		{"missing structured result", `{"status":"completed","output":[{"content":[]}]}`, http.StatusOK, "did not contain structured output"},
		{"invalid criteria", `{"status":"completed","output":[{"content":[{"type":"output_text","text":"{\"intent\":\"invalid\",\"quantity\":1,\"search_terms\":[\"pan\"],\"sort_by\":\"relevance\"}"}]}]}`, http.StatusOK, "invalid structured product request"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := fakeParser(tt.response, tt.status, nil).ParseProductRequest(context.Background(), "pan", nil)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestParseProductRequestRequiresAPIKey(t *testing.T) {
	_, err := NewOpenAIParser("", "model").ParseProductRequest(context.Background(), "pan", nil)
	if err != ErrNotConfigured {
		t.Fatalf("error = %v, want %v", err, ErrNotConfigured)
	}
}

func TestParseProductRequestWithTimeZone(t *testing.T) {
	response := `{"status":"completed","output":[{"content":[{"type":"output_text","text":"{\"intent\":\"schedule\",\"quantity\":1,\"scheduled_at\":\"2030-05-01T18:00:00+03:00\",\"search_terms\":[\"pan\"],\"sort_by\":\"relevance\"}"}]}]}`
	parser := fakeParser(response, http.StatusOK, func(request *http.Request) {
		var body struct {
			Input []struct {
				Content string `json:"content"`
			} `json:"input"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if !strings.Contains(body.Input[0].Content, "Europe/Istanbul") || !strings.Contains(body.Input[0].Content, "current local date and time") {
			t.Errorf("timezone context missing from prompt: %#v", body.Input)
		}
	})
	criteria, err := parser.ParseProductRequestWithTimeZone(context.Background(), "schedule a pan", nil, "Europe/Istanbul")
	if err != nil {
		t.Fatal(err)
	}
	if criteria.ScheduledAt == nil || !criteria.ScheduledAt.After(time.Now()) {
		t.Fatalf("scheduled time was not parsed: %#v", criteria.ScheduledAt)
	}
	if _, err := parser.ParseProductRequestWithTimeZone(context.Background(), "schedule", nil, "Not/AZone"); err == nil {
		t.Fatal("invalid timezone should fail")
	}
}

func TestCompareProductsValidatesRecommendation(t *testing.T) {
	firstID, secondID := uuid.New(), uuid.New()
	validOutput := func(id string) string {
		return `{"status":"completed","output":[{"content":[{"type":"output_text","text":"{\"summary\":\"  Better value  \",\"tradeoffs\":[\"  costs less  \"],\"recommended_product_id\":\"` + id + `\",\"recommendation_reason\":\"  lower price  \"}"}]}]}`
	}
	products := []models.MatchedProduct{{Product: models.Product{ID: firstID, Name: "Pan A", PriceCents: 1000, Currency: "USD", Stock: 2}, ShopName: "Shop A"}, {Product: models.Product{ID: secondID, Name: "Pan B", PriceCents: 1200, Currency: "USD", Stock: 3}, ShopName: "Shop B"}}
	var sentBody struct {
		Input []struct {
			Content string `json:"content"`
		} `json:"input"`
	}
	parser := fakeParser(validOutput(firstID.String()), http.StatusOK, func(request *http.Request) {
		if err := json.NewDecoder(request.Body).Decode(&sentBody); err != nil {
			t.Errorf("decode request: %v", err)
		}
	})
	comparison, err := parser.CompareProducts(context.Background(), "compare pans", products)
	if err != nil {
		t.Fatal(err)
	}
	if comparison.Summary != "Better value" || comparison.RecommendedProductID == nil || *comparison.RecommendedProductID != firstID {
		t.Fatalf("unexpected comparison: %#v", comparison)
	}
	if !strings.Contains(sentBody.Input[1].Content, "Pan A") || !strings.Contains(sentBody.Input[1].Content, "Shop B") {
		t.Fatalf("candidate facts missing from prompt: %#v", sentBody.Input)
	}

	comparison, err = fakeParser(validOutput(uuid.NewString()), http.StatusOK, nil).CompareProducts(context.Background(), "compare pans", products)
	if err != nil {
		t.Fatal(err)
	}
	if comparison.RecommendedProductID != nil || comparison.RecommendationReason != "" {
		t.Fatalf("unknown recommendation should be discarded: %#v", comparison)
	}
}

func TestResolveProductMatchesOnlyReturnsCatalogIDs(t *testing.T) {
	wantedID, otherID := uuid.New(), uuid.New()
	response := `{"status":"completed","output":[{"content":[{"type":"output_text","text":"{\"product_ids\":[\"` + wantedID.String() + `\",\"` + uuid.NewString() + `\",\"not-a-uuid\",\"` + wantedID.String() + `\"]}"}]}]}`
	parser := fakeParser(response, http.StatusOK, func(request *http.Request) {
		var body struct {
			Input []struct {
				Content string `json:"content"`
			} `json:"input"`
		}
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if len(body.Input) != 2 || !strings.Contains(body.Input[1].Content, "cast iron pan") || !strings.Contains(body.Input[1].Content, wantedID.String()) {
			t.Errorf("catalog candidates missing from resolver request: %#v", body.Input)
		}
	})
	matches, err := parser.ResolveProductMatches(context.Background(), "cast iron pan", []models.Product{
		{ID: wantedID, Name: "10-Inch Cast Iron Skillet", Description: "Cast iron cookware."},
		{ID: otherID, Name: "Stainless Steel Frying Pan", Description: "Stainless steel cookware."},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 || matches[0] != wantedID {
		t.Fatalf("matches = %#v, want only %s", matches, wantedID)
	}
}

func TestCompareProductsRejectsInvalidInputs(t *testing.T) {
	if _, err := NewOpenAIParser("", "model").CompareProducts(context.Background(), "compare", nil); err != ErrNotConfigured {
		t.Fatalf("error = %v", err)
	}
	parser := NewOpenAIParser("key", "model")
	if _, err := parser.CompareProducts(context.Background(), "compare", []models.MatchedProduct{{}}); err == nil {
		t.Fatal("comparison requires at least two products")
	}
	bad := fakeParser(`{"status":"completed","output":[{"content":[{"type":"output_text","text":"{\"summary\":\"  \",\"tradeoffs\":[],\"recommended_product_id\":null,\"recommendation_reason\":\"\"}"}]}]}`, http.StatusOK, nil)
	products := []models.MatchedProduct{{Product: models.Product{ID: uuid.New()}}, {Product: models.Product{ID: uuid.New()}}}
	if _, err := bad.CompareProducts(context.Background(), "compare", products); err == nil || !strings.Contains(err.Error(), "summary is empty") {
		t.Fatalf("error = %v, want empty summary error", err)
	}
}
