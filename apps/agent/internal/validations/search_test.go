package validations

import (
	"strings"
	"testing"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

func TestValidateSearchRequest(t *testing.T) {
	tests := []struct {
		name    string
		request models.SearchRequest
		wantErr bool
	}{
		{"valid", models.SearchRequest{Request: "compare pans", TimeZone: "Europe/Istanbul"}, false},
		{"empty request", models.SearchRequest{Request: "  "}, true},
		{"request too long", models.SearchRequest{Request: strings.Repeat("a", 2001)}, true},
		{"valid UTC timezone", models.SearchRequest{Request: "mugs", TimeZone: "UTC"}, false},
		{"invalid timezone", models.SearchRequest{Request: "mugs", TimeZone: "Not/A_Timezone"}, true},
		{"timezone optional", models.SearchRequest{Request: "mugs"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateSearchRequest(tt.request); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateCreatePurchaseRequest(t *testing.T) {
	valid := models.CreatePurchaseRequest{Items: []models.CreatePurchaseItemRequest{{ProductID: uuid.New(), Quantity: 1}}, Currency: "USD"}
	tests := []struct {
		name    string
		mutate  func(*models.CreatePurchaseRequest)
		wantErr bool
	}{
		{"valid", func(*models.CreatePurchaseRequest) {}, false},
		{"empty item list", func(r *models.CreatePurchaseRequest) { r.Items = nil }, true},
		{"too many items", func(r *models.CreatePurchaseRequest) { r.Items = make([]models.CreatePurchaseItemRequest, 51) }, true},
		{"missing product id", func(r *models.CreatePurchaseRequest) { r.Items[0].ProductID = uuid.Nil }, true},
		{"zero quantity", func(r *models.CreatePurchaseRequest) { r.Items[0].Quantity = 0 }, true},
		{"negative quantity", func(r *models.CreatePurchaseRequest) { r.Items[0].Quantity = -1 }, true},
		{"duplicate product", func(r *models.CreatePurchaseRequest) { r.Items = append(r.Items, r.Items[0]) }, true},
		{"zero budget", func(r *models.CreatePurchaseRequest) { v := int64(0); r.MaxTotalCents = &v }, true},
		{"valid budget", func(r *models.CreatePurchaseRequest) { v := int64(1000); r.MaxTotalCents = &v }, false},
		{"negative minimum", func(r *models.CreatePurchaseRequest) { v := int64(-1); r.MinPriceCents = &v }, true},
		{"negative maximum", func(r *models.CreatePurchaseRequest) { v := int64(-1); r.MaxPriceCents = &v }, true},
		{"inverted price range", func(r *models.CreatePurchaseRequest) {
			min, max := int64(100), int64(99)
			r.MinPriceCents, r.MaxPriceCents = &min, &max
		}, true},
		{"valid price range", func(r *models.CreatePurchaseRequest) {
			min, max := int64(100), int64(900)
			r.MinPriceCents, r.MaxPriceCents = &min, &max
		}, false},
		{"currency normalization accepted", func(r *models.CreatePurchaseRequest) { r.Currency = "usd" }, false},
		{"invalid currency", func(r *models.CreatePurchaseRequest) { r.Currency = "US1" }, true},
		{"natural language too long", func(r *models.CreatePurchaseRequest) { r.NaturalLanguage = strings.Repeat("a", 2001) }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := valid
			got.Items = append([]models.CreatePurchaseItemRequest(nil), valid.Items...)
			tt.mutate(&got)
			if err := ValidateCreatePurchaseRequest(got); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateCreateScheduledPurchaseRequest(t *testing.T) {
	valid := models.CreateScheduledPurchaseRequest{Items: []models.CreatePurchaseItemRequest{{ProductID: uuid.New(), Quantity: 1}}, ScheduledAt: time.Now().Add(time.Hour)}
	tests := []struct {
		name    string
		at      time.Time
		wantErr bool
	}{
		{"future time", time.Now().Add(time.Hour), false},
		{"past time", time.Now().Add(-time.Second), true},
		{"now", time.Now(), true},
		{"more than one year", time.Now().Add(366 * 24 * time.Hour), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := valid
			got.ScheduledAt = tt.at
			if err := ValidateCreateScheduledPurchaseRequest(got); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateSearchCriteria(t *testing.T) {
	valid := models.SearchCriteria{Intent: "compare", Quantity: 1, SearchTerms: []string{"pan"}, SortBy: "relevance"}
	purchase := models.SearchCriteria{Intent: "purchase", Quantity: 3, SearchTerms: []string{"lamp", "pan"}, RequestedItems: []models.RequestedSearchItem{{SearchTerm: "lamp", Quantity: 2}, {SearchTerm: "pan", Quantity: 1}}, SortBy: "relevance"}
	tests := []struct {
		name    string
		mutate  func(*models.SearchCriteria)
		wantErr bool
	}{
		{"valid", func(*models.SearchCriteria) {}, false},
		{"valid multi-item purchase", func(c *models.SearchCriteria) { *c = purchase }, false},
		{"purchase without requested items", func(c *models.SearchCriteria) { c.Intent = "purchase" }, true},
		{"requested item without search term", func(c *models.SearchCriteria) { c.RequestedItems = []models.RequestedSearchItem{{Quantity: 1}} }, true},
		{"requested item with zero quantity", func(c *models.SearchCriteria) {
			c.RequestedItems = []models.RequestedSearchItem{{SearchTerm: "lamp", Quantity: 0}}
		}, true},
		{"duplicate requested item terms", func(c *models.SearchCriteria) {
			c.RequestedItems = []models.RequestedSearchItem{{SearchTerm: "Lamp", Quantity: 1}, {SearchTerm: "lamp", Quantity: 2}}
		}, true},
		{"history intent", func(c *models.SearchCriteria) { c.Intent = "history" }, false},
		{"unknown intent", func(c *models.SearchCriteria) { c.Intent = "refund" }, true},
		{"zero quantity", func(c *models.SearchCriteria) { c.Quantity = 0 }, true},
		{"no search terms", func(c *models.SearchCriteria) { c.SearchTerms = nil }, true},
		{"too many search terms", func(c *models.SearchCriteria) { c.SearchTerms = []string{"a", "b", "c", "d", "e", "f"} }, true},
		{"blank term", func(c *models.SearchCriteria) { c.SearchTerms = []string{" "} }, true},
		{"long term", func(c *models.SearchCriteria) { c.SearchTerms = []string{strings.Repeat("x", 121)} }, true},
		{"duplicate terms ignoring case", func(c *models.SearchCriteria) { c.SearchTerms = []string{"Pan", "pan"} }, true},
		{"negative min price", func(c *models.SearchCriteria) { v := int64(-1); c.MinPriceCents = &v }, true},
		{"negative max price", func(c *models.SearchCriteria) { v := int64(-1); c.MaxPriceCents = &v }, true},
		{"negative total", func(c *models.SearchCriteria) { v := int64(-1); c.MaxTotalCents = &v }, true},
		{"inverted range", func(c *models.SearchCriteria) {
			min, max := int64(2), int64(1)
			c.MinPriceCents, c.MaxPriceCents = &min, &max
		}, true},
		{"bad currency", func(c *models.SearchCriteria) { v := "U$D"; c.Currency = &v }, true},
		{"valid currency", func(c *models.SearchCriteria) { v := "USD"; c.Currency = &v }, false},
		{"unsupported sort", func(c *models.SearchCriteria) { c.SortBy = "random" }, true},
		{"price ascending", func(c *models.SearchCriteria) { c.SortBy = "price_asc" }, false},
		{"price descending", func(c *models.SearchCriteria) { c.SortBy = "price_desc" }, false},
		{"schedule in past", func(c *models.SearchCriteria) { v := time.Now().Add(-time.Minute); c.ScheduledAt = &v }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := valid
			got.SearchTerms = append([]string(nil), valid.SearchTerms...)
			got.RequestedItems = append([]models.RequestedSearchItem(nil), valid.RequestedItems...)
			tt.mutate(&got)
			if err := ValidateSearchCriteria(got); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
