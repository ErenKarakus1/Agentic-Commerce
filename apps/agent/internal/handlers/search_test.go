package handlers

import (
	"testing"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

func TestRequestedPurchaseItemsKeepsPerProductQuantities(t *testing.T) {
	lampID, panID := uuid.New(), uuid.New()
	criteria := models.SearchCriteria{
		Intent:      "purchase",
		Quantity:    3,
		SearchTerms: []string{"Juniper Brass Desk Lamp", "10-Inch Cast Iron Skillet"},
		RequestedItems: []models.RequestedSearchItem{
			{SearchTerm: "Juniper Brass Desk Lamp", Quantity: 2},
			{SearchTerm: "10-Inch Cast Iron Skillet", Quantity: 1},
		},
	}
	results := []models.MatchedProduct{
		{Product: models.Product{ID: lampID}, MatchedTerm: "Juniper Brass Desk Lamp"},
		{Product: models.Product{ID: panID}, MatchedTerm: "10-Inch Cast Iron Skillet"},
	}

	items, ok := requestedPurchaseItems(criteria, results, nil)
	if !ok {
		t.Fatal("expected every requested item to resolve")
	}
	if len(items) != 2 {
		t.Fatalf("got %d order items, want 2: %#v", len(items), items)
	}
	if items[0].ProductID != lampID || items[0].Quantity != 2 {
		t.Fatalf("lamp order item = %#v, want product %s quantity 2", items[0], lampID)
	}
	if items[1].ProductID != panID || items[1].Quantity != 1 {
		t.Fatalf("pan order item = %#v, want product %s quantity 1", items[1], panID)
	}
}

func TestRequestedPurchaseItemsSupportsThreeDistinctProducts(t *testing.T) {
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	criteria := models.SearchCriteria{
		Intent:      "purchase",
		Quantity:    7,
		SearchTerms: []string{"desk lamp", "cast iron skillet", "coffee beans"},
		RequestedItems: []models.RequestedSearchItem{
			{SearchTerm: "desk lamp", Quantity: 3},
			{SearchTerm: "cast iron skillet", Quantity: 1},
			{SearchTerm: "coffee beans", Quantity: 3},
		},
	}
	results := []models.MatchedProduct{
		{Product: models.Product{ID: ids[0]}, MatchedTerm: "desk lamp"},
		{Product: models.Product{ID: ids[1]}, MatchedTerm: "cast iron skillet"},
		{Product: models.Product{ID: ids[2]}, MatchedTerm: "coffee beans"},
	}

	items, ok := requestedPurchaseItems(criteria, results, nil)
	if !ok {
		t.Fatal("expected all three requested items to resolve")
	}
	if len(items) != 3 {
		t.Fatalf("got %d order items, want 3: %#v", len(items), items)
	}
	wantQuantities := []int{3, 1, 3}
	for i, item := range items {
		if item.ProductID != ids[i] || item.Quantity != wantQuantities[i] {
			t.Errorf("order item %d = %#v, want product %s quantity %d", i, item, ids[i], wantQuantities[i])
		}
	}
}

func TestRecommendedComparisonPurchaseBuysOnlyRecommendedProduct(t *testing.T) {
	firstID, recommendedID, thirdID := uuid.New(), uuid.New(), uuid.New()
	criteria := models.SearchCriteria{
		Intent: "purchase", Quantity: 1,
		RequestedItems: []models.RequestedSearchItem{
			{SearchTerm: "cast iron pan", Quantity: 1},
			{SearchTerm: "stainless steel pan", Quantity: 1},
			{SearchTerm: "carbon steel pan", Quantity: 1},
		},
	}
	results := []models.MatchedProduct{
		{Product: models.Product{ID: firstID}, MatchedTerm: "cast iron pan"},
		{Product: models.Product{ID: recommendedID}, MatchedTerm: "stainless steel pan"},
		{Product: models.Product{ID: thirdID}, MatchedTerm: "carbon steel pan"},
	}
	comparison := &models.ProductComparison{RecommendedProductID: &recommendedID}

	items, ok := requestedPurchaseItems(criteria, results, comparison)
	if !ok || len(items) != 1 || items[0].ProductID != recommendedID || items[0].Quantity != 1 {
		t.Fatalf("recommended purchase items = %#v, ok=%t; want only recommended product %s", items, ok, recommendedID)
	}
}

func TestRecommendedComparisonPurchaseStopsWithoutRecommendation(t *testing.T) {
	criteria := models.SearchCriteria{
		Intent: "purchase", Quantity: 1,
		RequestedItems: []models.RequestedSearchItem{{SearchTerm: "cast iron pan", Quantity: 1}, {SearchTerm: "stainless steel pan", Quantity: 1}},
	}
	results := []models.MatchedProduct{
		{Product: models.Product{ID: uuid.New()}, MatchedTerm: "cast iron pan"},
		{Product: models.Product{ID: uuid.New()}, MatchedTerm: "stainless steel pan"},
	}
	items, ok := requestedPurchaseItems(criteria, results, &models.ProductComparison{})
	if ok || len(items) != 0 {
		t.Fatalf("purchase without a recommendation returned %#v, ok=%t; want no purchase", items, ok)
	}
}

func TestRequestedPurchaseItemsDoesNotReturnPartialOrder(t *testing.T) {
	criteria := models.SearchCriteria{
		Intent:         "purchase",
		Quantity:       3,
		SearchTerms:    []string{"lamp", "pan"},
		RequestedItems: []models.RequestedSearchItem{{SearchTerm: "lamp", Quantity: 2}, {SearchTerm: "pan", Quantity: 1}},
	}
	results := []models.MatchedProduct{{Product: models.Product{ID: uuid.New()}, MatchedTerm: "lamp"}}

	items, ok := requestedPurchaseItems(criteria, results, nil)
	if ok || len(items) != 0 {
		t.Fatalf("got items %#v and ok=%t, want no partial order", items, ok)
	}
}
