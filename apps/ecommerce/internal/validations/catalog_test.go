package validations

import (
	"strings"
	"testing"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/models"
	"github.com/google/uuid"
)

func TestValidateCreateShopRequest(t *testing.T) {
	tests := []struct {
		name    string
		shop    models.CreateShopRequest
		wantErr bool
	}{
		{"valid", models.CreateShopRequest{Name: "Kitchen Shop"}, false},
		{"trims surrounding spaces", models.CreateShopRequest{Name: "  Shop  "}, false},
		{"empty name", models.CreateShopRequest{Name: "  "}, true},
		{"name too long", models.CreateShopRequest{Name: strings.Repeat("x", 121)}, true},
		{"description too long", models.CreateShopRequest{Name: "Shop", Description: strings.Repeat("x", 2001)}, true},
		{"unicode name counted as runes", models.CreateShopRequest{Name: strings.Repeat("界", 120)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidateCreateShopRequest(tt.shop); (err != nil) != tt.wantErr {
				t.Fatalf("ValidateCreateShopRequest() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateCreateProductRequest(t *testing.T) {
	valid := models.CreateProductRequest{ShopID: uuid.New(), Name: "Pan", PriceCents: 1200, Currency: "USD", Stock: 12}
	tests := []struct {
		name    string
		mutate  func(*models.CreateProductRequest)
		wantErr bool
	}{
		{"valid", func(*models.CreateProductRequest) {}, false},
		{"missing shop", func(p *models.CreateProductRequest) { p.ShopID = uuid.Nil }, true},
		{"empty name", func(p *models.CreateProductRequest) { p.Name = " " }, true},
		{"long name", func(p *models.CreateProductRequest) { p.Name = strings.Repeat("x", 161) }, true},
		{"long description", func(p *models.CreateProductRequest) { p.Description = strings.Repeat("x", 4001) }, true},
		{"zero price", func(p *models.CreateProductRequest) { p.PriceCents = 0 }, true},
		{"negative price", func(p *models.CreateProductRequest) { p.PriceCents = -1 }, true},
		{"short currency", func(p *models.CreateProductRequest) { p.Currency = "US" }, true},
		{"non-letter currency", func(p *models.CreateProductRequest) { p.Currency = "U$D" }, true},
		{"unicode currency", func(p *models.CreateProductRequest) { p.Currency = "US界" }, true},
		{"zero stock allowed", func(p *models.CreateProductRequest) { p.Stock = 0 }, false},
		{"negative stock", func(p *models.CreateProductRequest) { p.Stock = -1 }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := valid
			tt.mutate(&got)
			if err := ValidateCreateProductRequest(got); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateCreateOrderRequest(t *testing.T) {
	productID := uuid.New()
	valid := models.CreateOrderRequest{Items: []models.CreateOrderItemRequest{{ProductID: productID, Quantity: 1}}, Currency: "USD"}
	tests := []struct {
		name    string
		mutate  func(*models.CreateOrderRequest)
		wantErr bool
	}{
		{"valid", func(*models.CreateOrderRequest) {}, false},
		{"no items", func(r *models.CreateOrderRequest) { r.Items = nil }, true},
		{"too many items", func(r *models.CreateOrderRequest) { r.Items = make([]models.CreateOrderItemRequest, 51) }, true},
		{"missing product", func(r *models.CreateOrderRequest) { r.Items[0].ProductID = uuid.Nil }, true},
		{"zero quantity", func(r *models.CreateOrderRequest) { r.Items[0].Quantity = 0 }, true},
		{"duplicate product", func(r *models.CreateOrderRequest) { r.Items = append(r.Items, r.Items[0]) }, true},
		{"negative max total", func(r *models.CreateOrderRequest) { v := int64(-1); r.MaxTotalCents = &v }, true},
		{"zero max total", func(r *models.CreateOrderRequest) { v := int64(0); r.MaxTotalCents = &v }, true},
		{"negative minimum price", func(r *models.CreateOrderRequest) { v := int64(-1); r.MinPriceCents = &v }, true},
		{"minimum above maximum", func(r *models.CreateOrderRequest) {
			min, max := int64(500), int64(499)
			r.MinPriceCents, r.MaxPriceCents = &min, &max
		}, true},
		{"valid price bounds", func(r *models.CreateOrderRequest) {
			min, max := int64(500), int64(1500)
			r.MinPriceCents, r.MaxPriceCents = &min, &max
		}, false},
		{"lowercase currency accepted", func(r *models.CreateOrderRequest) { r.Currency = "usd" }, false},
		{"invalid currency", func(r *models.CreateOrderRequest) { r.Currency = "US1" }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := valid
			got.Items = append([]models.CreateOrderItemRequest(nil), valid.Items...)
			tt.mutate(&got)
			if err := ValidateCreateOrderRequest(got); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidatePaymentConfirmationRequest(t *testing.T) {
	valid := models.PaymentConfirmationRequest{PaymentReference: uuid.New(), AmountCents: 1200, Currency: "USD"}
	tests := []struct {
		name    string
		request models.PaymentConfirmationRequest
		wantErr bool
	}{
		{"valid", valid, false},
		{"missing reference", models.PaymentConfirmationRequest{AmountCents: 1, Currency: "USD"}, true},
		{"zero amount", models.PaymentConfirmationRequest{PaymentReference: valid.PaymentReference, Currency: "USD"}, true},
		{"negative amount", models.PaymentConfirmationRequest{PaymentReference: valid.PaymentReference, AmountCents: -1, Currency: "USD"}, true},
		{"invalid currency", models.PaymentConfirmationRequest{PaymentReference: valid.PaymentReference, AmountCents: 1, Currency: "US1"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ValidatePaymentConfirmationRequest(tt.request); (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
