package services

import (
	"strings"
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

func TestProductSearchVariantsIncludeCookwareSynonyms(t *testing.T) {
	tests := []struct {
		query string
		want  string
	}{
		{query: "cast iron pan", want: "cast iron skillet"},
		{query: "stainless-steel pan", want: "stainless steel frying pan"},
		{query: "pans", want: "skillet"},
		{query: "cast iron skillet", want: "cast iron pan"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			for _, variant := range productSearchVariants(tt.query) {
				if strings.EqualFold(variant, tt.want) {
					return
				}
			}
			t.Fatalf("variants for %q do not include %q: %#v", tt.query, tt.want, productSearchVariants(tt.query))
		})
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
