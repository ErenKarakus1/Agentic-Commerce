package repository

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestDemoPurchasesCoverHistoryPromptExamples(t *testing.T) {
	agentID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	now := time.Date(2027, time.January, 2, 12, 0, 0, 0, time.UTC)
	purchases := demoPurchases(agentID, now)
	if len(purchases) != 8 {
		t.Fatalf("got %d sample purchases, want 8", len(purchases))
	}

	panCount, grinderCount := 0, 0
	for index, purchase := range purchases {
		if purchase.OrderID == uuid.Nil || purchase.PaymentReference == uuid.Nil || len(purchase.Items) != 1 {
			t.Fatalf("sample purchase %d is incomplete: %#v", index, purchase)
		}
		item := purchase.Items[0]
		if item.Quantity != 1 || item.SubtotalCents != item.UnitPriceCents {
			t.Fatalf("sample purchase %d has inconsistent item totals: %#v", index, item)
		}
		if item.ProductName == "Northside Compact Coffee Grinder" {
			grinderCount++
		} else if item.ProductName == "12-Inch Carbon Steel Frying Pan" || item.ProductName == "Stainless Steel Everyday Frying Pan" {
			panCount++
		} else {
			t.Fatalf("sample purchase contains an item outside the seeded catalog: %q", item.ProductName)
		}
	}
	if panCount != 5 || grinderCount != 3 {
		t.Fatalf("sample history has %d pans and %d grinders, want 5 and 3", panCount, grinderCount)
	}
	if purchases[0].Items[0].ProductName != "12-Inch Carbon Steel Frying Pan" {
		t.Fatalf("newest sample pan is %q, want the carbon steel pan", purchases[0].Items[0].ProductName)
	}
	if !purchases[0].PurchasedAt.Before(now) {
		t.Fatalf("sample purchase date %v is not in the past", purchases[0].PurchasedAt)
	}
	if purchases[0].OrderID != demoPurchases(agentID, now)[0].OrderID {
		t.Fatal("sample order IDs must be stable across restarts")
	}
}
