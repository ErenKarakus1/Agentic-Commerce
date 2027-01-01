package models

type SearchRequest struct {
	Request string `json:"request"`
}

type SearchCriteria struct {
	Intent        string   `json:"intent"`
	SearchTerms   []string `json:"search_terms"`
	MinPriceCents *int64   `json:"min_price_cents"`
	MaxPriceCents *int64   `json:"max_price_cents"`
	Currency      *string  `json:"currency"`
	ShopName      *string  `json:"shop_name"`
	InStockOnly   bool     `json:"in_stock_only"`
	SortBy        string   `json:"sort_by"`
}

type Product struct {
	ID          int64  `json:"id"`
	ShopID      int64  `json:"shop_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceCents  int64  `json:"price_cents"`
	Currency    string `json:"currency"`
	Stock       int    `json:"stock"`
}

type Shop struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type MatchedProduct struct {
	Product     Product `json:"product"`
	ShopName    string  `json:"shop_name"`
	MatchedTerm string  `json:"matched_term"`
}

type SearchResponse struct {
	Criteria SearchCriteria   `json:"criteria"`
	Results  []MatchedProduct `json:"results"`
}
