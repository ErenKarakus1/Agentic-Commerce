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
