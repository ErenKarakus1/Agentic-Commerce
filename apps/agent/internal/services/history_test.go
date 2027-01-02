package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/ecommerceclient"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/llm"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

func TestMatchingPurchaseHistoryFiltersAndLimitsNewestMatches(t *testing.T) {
	olderPanID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	newerPanID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	history := []models.PurchaseHistoryEntry{
		{OrderID: uuid.New(), PurchasedAt: time.Date(2025, 6, 4, 0, 0, 0, 0, time.UTC), Items: []models.OrderItem{{ProductName: "Coffee Grinder", Quantity: 1}}},
		{OrderID: newerPanID, Currency: "USD", IsDemo: true, PurchasedAt: time.Date(2025, 6, 3, 0, 0, 0, 0, time.UTC), Items: []models.OrderItem{{ProductName: "Everyday Pan", Quantity: 1, SubtotalCents: 3900}, {ProductName: "Coffee Grinder", Quantity: 1, SubtotalCents: 2500}}},
		{OrderID: olderPanID, Currency: "USD", PurchasedAt: time.Date(2025, 5, 30, 0, 0, 0, 0, time.UTC), Items: []models.OrderItem{{ProductName: "Cast Iron Pan", Quantity: 2, SubtotalCents: 8000}}},
	}

	got := matchingPurchaseHistory(history, []string{"pans"}, 1)
	if len(got) != 1 {
		t.Fatalf("got %d matching purchases, want 1: %#v", len(got), got)
	}
	if got[0].OrderID != newerPanID || len(got[0].Items) != 1 || got[0].Items[0].ProductName != "Everyday Pan" {
		t.Fatalf("unexpected newest matching purchase: %#v", got[0])
	}
	if got[0].Currency != "USD" || got[0].Items[0].SubtotalCents != 3900 {
		t.Fatalf("purchase details were not preserved: %#v", got[0])
	}
	if !got[0].IsDemo {
		t.Fatal("sample purchase marker was not preserved")
	}
}

type catalogResolverStub struct {
	criteria   models.SearchCriteria
	matches    map[string][]uuid.UUID
	comparison *models.ProductComparison
}

func (s catalogResolverStub) ParseProductRequest(context.Context, string, []models.PurchaseHistoryEntry) (models.SearchCriteria, error) {
	return s.criteria, nil
}

func (s catalogResolverStub) ResolveProductMatches(_ context.Context, phrase string, _ []models.Product) ([]uuid.UUID, error) {
	return s.matches[phrase], nil
}

func (s catalogResolverStub) CompareProducts(context.Context, string, []models.MatchedProduct) (models.ProductComparison, error) {
	if s.comparison == nil {
		return models.ProductComparison{}, nil
	}
	return *s.comparison, nil
}

var _ llm.Parser = catalogResolverStub{}
var _ llm.CatalogProductResolver = catalogResolverStub{}
var _ llm.Comparer = catalogResolverStub{}

func TestProductSearchVariantsPreserveMultiwordContext(t *testing.T) {
	variants := productSearchVariants("Northside Roasters coffee beans")
	if len(variants) != 2 || variants[1] != "Northside Roasters coffee bean" {
		t.Fatalf("variants = %#v, want only the full phrase and its plural-normalized form", variants)
	}
	for _, variant := range variants {
		if strings.EqualFold(variant, "bean") {
			t.Fatalf("multiword context was discarded: %#v", variants)
		}
	}
}

func TestProductMatchesCriteriaAppliesTotalBudgetToQuantity(t *testing.T) {
	maxTotal := int64(5000)
	criteria := models.SearchCriteria{Intent: "search", Quantity: 2, MaxTotalCents: &maxTotal}
	if productMatchesCriteria(models.Product{PriceCents: 2800}, criteria, "desk lamps") {
		t.Fatal("two $28 lamps should not fit a $50 total budget")
	}
	if !productMatchesCriteria(models.Product{PriceCents: 2400}, criteria, "desk lamps") {
		t.Fatal("two $24 lamps should fit a $50 total budget")
	}
}

func TestSearchUsesCatalogAwareResolutionForUnmatchedTerms(t *testing.T) {
	shopID := uuid.New()
	castIronID, stainlessID := uuid.New(), uuid.New()
	products := []models.Product{
		{ID: castIronID, ShopID: shopID, Name: "10-Inch Cast Iron Skillet", Description: "Cast iron cookware", PriceCents: 3200, Currency: "USD", Stock: 10},
		{ID: stainlessID, ShopID: shopID, Name: "Stainless Steel Everyday Frying Pan", Description: "Stainless steel cookware", PriceCents: 3800, Currency: "USD", Stock: 10},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/shops":
			_ = json.NewEncoder(w).Encode([]models.Shop{{ID: shopID, Name: "Demo Kitchen"}})
		case "/api/v1/products":
			if r.URL.Query().Get("q") != "" {
				_ = json.NewEncoder(w).Encode([]models.Product{})
				return
			}
			_ = json.NewEncoder(w).Encode(products)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	criteria := models.SearchCriteria{Intent: "compare", Quantity: 1, SearchTerms: []string{"cast iron pan", "stainless steel pan"}, SortBy: "relevance"}
	parser := catalogResolverStub{criteria: criteria, matches: map[string][]uuid.UUID{
		"cast iron pan":       {castIronID},
		"stainless steel pan": {stainlessID},
	}}
	service := &AgentService{parser: parser, catalog: ecommerceclient.New(server.URL, "")}
	response, err := service.Search(context.Background(), models.SearchRequest{Request: "Compare a cast-iron pan and a stainless-steel pan"})
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Results) != 2 {
		t.Fatalf("got %d results, want both semantically matched products: %#v", len(response.Results), response.Results)
	}
	matched := map[string]uuid.UUID{}
	for _, result := range response.Results {
		matched[result.MatchedTerm] = result.Product.ID
	}
	if matched["cast iron pan"] != castIronID || matched["stainless steel pan"] != stainlessID {
		t.Fatalf("semantic matches = %#v", matched)
	}
}

func TestSearchComparesMultipleCandidatesForBestItemPurchase(t *testing.T) {
	shopID := uuid.New()
	castIronID, stainlessID := uuid.New(), uuid.New()
	products := []models.Product{
		{ID: castIronID, ShopID: shopID, Name: "10-Inch Cast Iron Skillet", Description: "Cast iron cookware", PriceCents: 3200, Currency: "USD", Stock: 10},
		{ID: stainlessID, ShopID: shopID, Name: "Stainless Steel Everyday Frying Pan", Description: "Stainless steel cookware", PriceCents: 3800, Currency: "USD", Stock: 10},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1/shops":
			_ = json.NewEncoder(w).Encode([]models.Shop{{ID: shopID, Name: "Demo Kitchen"}})
		case "/api/v1/products":
			if r.URL.Query().Get("q") != "" {
				_ = json.NewEncoder(w).Encode([]models.Product{})
				return
			}
			_ = json.NewEncoder(w).Encode(products)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	criteria := models.SearchCriteria{
		Intent: "purchase", Quantity: 1, MaxTotalCents: func() *int64 { v := int64(10000); return &v }(),
		RequestedItems: []models.RequestedSearchItem{{SearchTerm: "cast iron pan", Quantity: 1}, {SearchTerm: "stainless steel pan", Quantity: 1}},
	}
	parser := catalogResolverStub{
		criteria:   criteria,
		matches:    map[string][]uuid.UUID{"cast iron pan": {castIronID}, "stainless steel pan": {stainlessID}},
		comparison: &models.ProductComparison{RecommendedProductID: &stainlessID},
	}
	service := &AgentService{parser: parser, catalog: ecommerceclient.New(server.URL, "")}
	response, err := service.Search(context.Background(), models.SearchRequest{Request: "Compare the pans and buy the best one for under $100"})
	if err != nil {
		t.Fatal(err)
	}
	if response.Comparison == nil || response.Comparison.RecommendedProductID == nil || *response.Comparison.RecommendedProductID != stainlessID {
		t.Fatalf("comparison recommendation = %#v, want %s", response.Comparison, stainlessID)
	}
	if len(response.Results) != 2 {
		t.Fatalf("candidate count = %d, want both pans", len(response.Results))
	}
}

func TestRequestsSingleBestCandidate(t *testing.T) {
	if !requestsSingleBestCandidate("Compare the pans and buy the best one for under $100") {
		t.Fatal("best candidate purchase was not recognized")
	}
	if requestsSingleBestCandidate("Buy a cast-iron pan and a stainless pan") {
		t.Fatal("explicit multi-product purchase was mistaken for a single best candidate")
	}
}

func TestResolveHistoryRankedItemsChoosesMostExpensiveMatchingPan(t *testing.T) {
	criteria := models.SearchCriteria{
		Intent:         "purchase",
		SearchTerms:    []string{"most expensive previously purchased pan"},
		RequestedItems: []models.RequestedSearchItem{{SearchTerm: "most expensive previously purchased pan", Quantity: 1}},
	}
	history := []models.PurchaseHistoryEntry{{
		Currency: "USD",
		Items: []models.OrderItem{
			{ProductName: "Ceramic Mug", Quantity: 1, UnitPriceCents: 2800},
			{ProductName: "Cast Iron Skillet", Quantity: 1, UnitPriceCents: 3200},
			{ProductName: "Carbon Steel Frying Pan", Quantity: 1, UnitPriceCents: 4200},
		},
	}}

	got := resolveHistoryRankedItems(criteria, history)
	if got.RequestedItems[0].SearchTerm != "Carbon Steel Frying Pan" || got.SearchTerms[0] != "Carbon Steel Frying Pan" {
		t.Fatalf("ranked history reference = %#v, want Carbon Steel Frying Pan", got)
	}
}

func TestResolveHistoryRankedItemsCanChooseCheapestAndLeavesUnknownCategoryAlone(t *testing.T) {
	criteria := models.SearchCriteria{
		Intent:         "purchase",
		SearchTerms:    []string{"cheapest previously purchased pan"},
		RequestedItems: []models.RequestedSearchItem{{SearchTerm: "cheapest previously purchased pan", Quantity: 1}},
	}
	history := []models.PurchaseHistoryEntry{{Currency: "USD", Items: []models.OrderItem{
		{ProductName: "Cast Iron Skillet", Quantity: 1, UnitPriceCents: 3200},
		{ProductName: "Carbon Steel Frying Pan", Quantity: 1, UnitPriceCents: 4200},
	}}}
	got := resolveHistoryRankedItems(criteria, history)
	if got.RequestedItems[0].SearchTerm != "Cast Iron Skillet" {
		t.Fatalf("cheapest pan reference = %q, want Cast Iron Skillet", got.RequestedItems[0].SearchTerm)
	}

	criteria.RequestedItems[0].SearchTerm = "most expensive previously purchased kettle"
	criteria.SearchTerms[0] = criteria.RequestedItems[0].SearchTerm
	got = resolveHistoryRankedItems(criteria, history)
	if got.RequestedItems[0].SearchTerm != "most expensive previously purchased kettle" {
		t.Fatalf("unmatched category was rewritten to %q", got.RequestedItems[0].SearchTerm)
	}
}

func TestResolveHistoryReferencesUsesMostRecentMatchingItem(t *testing.T) {
	history := []models.PurchaseHistoryEntry{
		{Currency: "USD", Items: []models.OrderItem{{ProductName: "Carbon Steel Frying Pan", Quantity: 1, UnitPriceCents: 4200}}},
		{Currency: "USD", Items: []models.OrderItem{{ProductName: "Stainless Steel Everyday Frying Pan", Quantity: 1, UnitPriceCents: 3800}}},
		{Currency: "USD", Items: []models.OrderItem{{ProductName: "10-Inch Cast Iron Skillet", Quantity: 1, UnitPriceCents: 3200}}},
	}
	criteria := models.SearchCriteria{
		Intent:         "purchase",
		Quantity:       1,
		SearchTerms:    []string{"10-Inch Cast Iron Skillet"},
		RequestedItems: []models.RequestedSearchItem{{SearchTerm: "10-Inch Cast Iron Skillet", Quantity: 1}},
	}

	got := resolveHistoryReferences(criteria, "Buy the same pan I bought last time", history)
	if got.RequestedItems[0].SearchTerm != "Carbon Steel Frying Pan" || got.SearchTerms[0] != "Carbon Steel Frying Pan" {
		t.Fatalf("last pan reference = %#v, want newest matching product", got)
	}
}

func TestResolveHistoryReferencesUsesNewestItemForSearch(t *testing.T) {
	history := []models.PurchaseHistoryEntry{{Items: []models.OrderItem{{ProductName: "Carbon Steel Frying Pan", Quantity: 1}}}}
	criteria := models.SearchCriteria{Intent: "search", Quantity: 1, SearchTerms: []string{"cast iron skillet"}}
	got := resolveHistoryReferences(criteria, "Find a pan like the one I bought last time", history)
	if len(got.SearchTerms) != 1 || got.SearchTerms[0] != "Carbon Steel Frying Pan" {
		t.Fatalf("history search reference = %#v, want newest matching product", got.SearchTerms)
	}
}
