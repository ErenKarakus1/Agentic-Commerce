package models

import (
	"time"

	"github.com/google/uuid"
)

type Shop struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type Product struct {
	ID          uuid.UUID `json:"id"`
	ShopID      uuid.UUID `json:"shop_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PriceCents  int64     `json:"price_cents"`
	Currency    string    `json:"currency"`
	Stock       int       `json:"stock"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
}

type CreateShopRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type CreateProductRequest struct {
	ShopID      uuid.UUID `json:"shop_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PriceCents  int64     `json:"price_cents"`
	Currency    string    `json:"currency"`
	Stock       int       `json:"stock"`
}

type UpdateProductRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceCents  int64  `json:"price_cents"`
	Currency    string `json:"currency"`
	Stock       int    `json:"stock"`
	Active      *bool  `json:"active,omitempty"`
}

type CreateOrderItemRequest struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  int       `json:"quantity"`
}

type CreateOrderRequest struct {
	Items         []CreateOrderItemRequest `json:"items"`
	MaxTotalCents *int64                   `json:"max_total_cents,omitempty"`
	MinPriceCents *int64                   `json:"min_price_cents,omitempty"`
	MaxPriceCents *int64                   `json:"max_price_cents,omitempty"`
	Currency      string                   `json:"currency,omitempty"`
}

type Order struct {
	ID               uuid.UUID   `json:"id"`
	Status           string      `json:"status"`
	Currency         string      `json:"currency"`
	TotalCents       int64       `json:"total_cents"`
	PaymentReference *uuid.UUID  `json:"payment_reference,omitempty"`
	Items            []OrderItem `json:"items"`
	CreatedAt        time.Time   `json:"created_at"`
	PaidAt           *time.Time  `json:"paid_at,omitempty"`
}

type OrderTrackingResponse struct {
	ID         uuid.UUID           `json:"id"`
	Status     string              `json:"status"`
	Currency   string              `json:"currency"`
	TotalCents int64               `json:"total_cents"`
	Items      []OrderTrackingItem `json:"items"`
	CreatedAt  time.Time           `json:"created_at"`
	PaidAt     *time.Time          `json:"paid_at,omitempty"`
}

type OrderTrackingItem struct {
	ProductName    string `json:"product_name"`
	UnitPriceCents int64  `json:"unit_price_cents"`
	Quantity       int    `json:"quantity"`
	SubtotalCents  int64  `json:"subtotal_cents"`
}

type OrderItem struct {
	ProductID      uuid.UUID `json:"product_id"`
	ShopID         uuid.UUID `json:"shop_id"`
	ProductName    string    `json:"product_name"`
	UnitPriceCents int64     `json:"unit_price_cents"`
	Quantity       int       `json:"quantity"`
	SubtotalCents  int64     `json:"subtotal_cents"`
}

type PaymentConfirmationRequest struct {
	PaymentReference uuid.UUID `json:"payment_reference"`
	AmountCents      int64     `json:"amount_cents"`
	Currency         string    `json:"currency"`
}

type OrderPaymentDetails struct {
	ID         uuid.UUID `json:"id"`
	Status     string    `json:"status"`
	TotalCents int64     `json:"total_cents"`
	Currency   string    `json:"currency"`
}
