package models

import (
	"github.com/google/uuid"
	"time"
)

type SearchRequest struct {
	Request  string `json:"request"`
	TimeZone string `json:"time_zone,omitempty"`
}

type SearchCriteria struct {
	Intent         string                `json:"intent"`
	Quantity       int                   `json:"quantity"`
	ScheduledAt    *time.Time            `json:"scheduled_at"`
	SearchTerms    []string              `json:"search_terms"`
	RequestedItems []RequestedSearchItem `json:"requested_items"`
	MinPriceCents  *int64                `json:"min_price_cents"`
	MaxPriceCents  *int64                `json:"max_price_cents"`
	MaxTotalCents  *int64                `json:"max_total_cents"`
	Currency       *string               `json:"currency"`
	ShopName       *string               `json:"shop_name"`
	InStockOnly    bool                  `json:"in_stock_only"`
	SortBy         string                `json:"sort_by"`
}

type RequestedSearchItem struct {
	SearchTerm string `json:"search_term"`
	Quantity   int    `json:"quantity"`
}

type Product struct {
	ID          uuid.UUID `json:"id"`
	ShopID      uuid.UUID `json:"shop_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PriceCents  int64     `json:"price_cents"`
	Currency    string    `json:"currency"`
	Stock       int       `json:"stock"`
}

type Shop struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type MatchedProduct struct {
	Product     Product `json:"product"`
	ShopName    string  `json:"shop_name"`
	MatchedTerm string  `json:"matched_term"`
}

type ProductComparison struct {
	Summary              string     `json:"summary"`
	Tradeoffs            []string   `json:"tradeoffs"`
	RecommendedProductID *uuid.UUID `json:"recommended_product_id"`
	RecommendationReason string     `json:"recommendation_reason"`
}

type SearchResponse struct {
	Criteria        SearchCriteria          `json:"criteria"`
	Results         []MatchedProduct        `json:"results"`
	UnmatchedItems  []RequestedSearchItem   `json:"unmatched_items,omitempty"`
	PurchaseHistory []PurchaseHistoryResult `json:"purchase_history"`
	Comparison      *ProductComparison      `json:"comparison,omitempty"`
	Action          *PurchaseAction         `json:"action,omitempty"`
}

type PurchaseHistoryResult struct {
	OrderID     uuid.UUID                `json:"order_id"`
	Currency    string                   `json:"currency"`
	PurchasedAt time.Time                `json:"purchased_at"`
	IsDemo      bool                     `json:"is_demo"`
	Items       []PurchaseHistoryProduct `json:"items"`
}

type PurchaseHistoryProduct struct {
	ProductName   string `json:"product_name"`
	Quantity      int    `json:"quantity"`
	SubtotalCents int64  `json:"subtotal_cents"`
}

type PurchaseAction struct {
	Kind    string  `json:"kind"`
	Order   Order   `json:"order"`
	Payment Payment `json:"payment"`
}

type ProductStockUpdate struct {
	ProductID uuid.UUID `json:"product_id"`
	Stock     int       `json:"stock"`
}

type ScheduledPaymentCancellationResponse struct {
	Payment      Payment              `json:"payment"`
	StockUpdates []ProductStockUpdate `json:"stock_updates"`
}

type CreatePurchaseItemRequest struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  int       `json:"quantity"`
}

type CreatePurchaseRequest struct {
	Items           []CreatePurchaseItemRequest `json:"items"`
	NaturalLanguage string                      `json:"natural_language,omitempty"`
	MaxTotalCents   *int64                      `json:"max_total_cents,omitempty"`
	MinPriceCents   *int64                      `json:"min_price_cents,omitempty"`
	MaxPriceCents   *int64                      `json:"max_price_cents,omitempty"`
	Currency        string                      `json:"currency,omitempty"`
}

type CreateScheduledPurchaseRequest struct {
	Items           []CreatePurchaseItemRequest `json:"items"`
	NaturalLanguage string                      `json:"natural_language,omitempty"`
	MaxTotalCents   *int64                      `json:"max_total_cents,omitempty"`
	MinPriceCents   *int64                      `json:"min_price_cents,omitempty"`
	MaxPriceCents   *int64                      `json:"max_price_cents,omitempty"`
	Currency        string                      `json:"currency,omitempty"`
	ScheduledAt     time.Time                   `json:"scheduled_at"`
}

type OrderItem struct {
	ProductID      uuid.UUID `json:"product_id"`
	ShopID         uuid.UUID `json:"shop_id"`
	ProductName    string    `json:"product_name"`
	UnitPriceCents int64     `json:"unit_price_cents"`
	Quantity       int       `json:"quantity"`
	SubtotalCents  int64     `json:"subtotal_cents"`
}

type Order struct {
	ID         uuid.UUID   `json:"id"`
	Status     string      `json:"status"`
	Currency   string      `json:"currency"`
	TotalCents int64       `json:"total_cents"`
	Items      []OrderItem `json:"items"`
	CreatedAt  string      `json:"created_at"`
}

type Payment struct {
	ID               uuid.UUID  `json:"id"`
	OrderID          uuid.UUID  `json:"order_id"`
	AgentID          uuid.UUID  `json:"agent_id"`
	PaymentReference uuid.UUID  `json:"payment_reference"`
	AmountCents      int64      `json:"amount_cents"`
	Currency         string     `json:"currency"`
	Status           string     `json:"status"`
	CreatedAt        time.Time  `json:"created_at"`
	ScheduledAt      *time.Time `json:"scheduled_at,omitempty"`
}

type PurchaseResponse struct {
	Order        Order   `json:"order"`
	Payment      Payment `json:"payment"`
	HistorySaved bool    `json:"history_saved"`
}

type PurchaseHistoryEntry struct {
	OrderID          uuid.UUID   `json:"order_id"`
	PaymentReference uuid.UUID   `json:"payment_reference"`
	TotalCents       int64       `json:"total_cents"`
	Currency         string      `json:"currency"`
	Items            []OrderItem `json:"items"`
	PurchasedAt      time.Time   `json:"purchased_at"`
	IsDemo           bool        `json:"is_demo"`
}

type ScheduledPurchaseResponse struct {
	Order   Order   `json:"order"`
	Payment Payment `json:"payment"`
}
