package services

import (
	"testing"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

func TestMatchingPurchaseHistoryFiltersAndLimitsNewestMatches(t *testing.T) {
	olderPanID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	newerPanID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	history := []models.PurchaseHistoryEntry{
		{OrderID: uuid.New(), PurchasedAt: time.Date(2025, 6, 4, 0, 0, 0, 0, time.UTC), Items: []models.OrderItem{{ProductName: "Coffee Grinder", Quantity: 1}}},
		{OrderID: newerPanID, Currency: "USD", PurchasedAt: time.Date(2025, 6, 3, 0, 0, 0, 0, time.UTC), Items: []models.OrderItem{{ProductName: "Everyday Pan", Quantity: 1, SubtotalCents: 3900}, {ProductName: "Coffee Grinder", Quantity: 1, SubtotalCents: 2500}}},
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
}
