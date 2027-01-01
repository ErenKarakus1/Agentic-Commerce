package validations

import (
	"errors"
	"strings"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
)

func ValidateSearchRequest(req models.SearchRequest) error {
	if strings.TrimSpace(req.Request) == "" {
		return errors.New("request is required")
	}
	if len([]rune(req.Request)) > 2000 {
		return errors.New("request must be at most 2000 characters")
	}
	if req.TimeZone != "" {
		if _, err := time.LoadLocation(req.TimeZone); err != nil {
			return errors.New("time_zone must be a valid IANA time zone")
		}
	}
	return nil
}

func ValidateCreatePurchaseRequest(req models.CreatePurchaseRequest) error {
	if len([]rune(req.NaturalLanguage)) > 2000 {
		return errors.New("natural_language must be at most 2000 characters")
	}
	if req.MaxTotalCents != nil && *req.MaxTotalCents <= 0 {
		return errors.New("max_total_cents must be positive")
	}
	if req.MinPriceCents != nil && *req.MinPriceCents < 0 {
		return errors.New("min_price_cents cannot be negative")
	}
	if req.MaxPriceCents != nil && *req.MaxPriceCents < 0 {
		return errors.New("max_price_cents cannot be negative")
	}
	if req.MinPriceCents != nil && req.MaxPriceCents != nil && *req.MinPriceCents > *req.MaxPriceCents {
		return errors.New("min_price_cents cannot exceed max_price_cents")
	}
	if req.Currency != "" && len(req.Currency) != 3 {
		return errors.New("currency must be a 3-letter code")
	}
	for _, char := range req.Currency {
		if char < 'A' || (char > 'Z' && char < 'a') || char > 'z' {
			return errors.New("currency must be a 3-letter code")
		}
	}
	if len(req.Items) == 0 {
		return errors.New("purchase must contain at least one item")
	}
	if len(req.Items) > 50 {
		return errors.New("purchase cannot contain more than 50 items")
	}
	seen := make(map[uuid.UUID]struct{}, len(req.Items))
	for _, item := range req.Items {
		if item.ProductID == uuid.Nil {
			return errors.New("product_id is required")
		}
		if item.Quantity < 1 {
			return errors.New("quantity must be a positive whole number")
		}
		if _, exists := seen[item.ProductID]; exists {
			return errors.New("each product may appear only once in a purchase")
		}
		seen[item.ProductID] = struct{}{}
	}
	return nil
}

func ValidateCreateScheduledPurchaseRequest(req models.CreateScheduledPurchaseRequest) error {
	if err := ValidateCreatePurchaseRequest(models.CreatePurchaseRequest{
		Items: req.Items, NaturalLanguage: req.NaturalLanguage, MaxTotalCents: req.MaxTotalCents,
		MinPriceCents: req.MinPriceCents, MaxPriceCents: req.MaxPriceCents, Currency: req.Currency,
	}); err != nil {
		return err
	}
	now := time.Now()
	if !req.ScheduledAt.After(now) {
		return errors.New("scheduled_at must be in the future")
	}
	if req.ScheduledAt.After(now.Add(365 * 24 * time.Hour)) {
		return errors.New("scheduled_at cannot be more than one year away")
	}
	return nil
}

func ValidateSearchCriteria(criteria models.SearchCriteria) error {
	if criteria.Intent != "search" && criteria.Intent != "compare" && criteria.Intent != "purchase" && criteria.Intent != "schedule" && criteria.Intent != "history" {
		return errors.New("intent must be search, compare, purchase, schedule, or history")
	}
	if criteria.Quantity < 1 {
		return errors.New("quantity must be a positive whole number")
	}
	if criteria.ScheduledAt != nil && !criteria.ScheduledAt.After(time.Now()) {
		return errors.New("scheduled_at must be in the future")
	}
	if len(criteria.SearchTerms) == 0 || len(criteria.SearchTerms) > 5 {
		return errors.New("one to five search terms are required")
	}
	seenTerms := make(map[string]struct{}, len(criteria.SearchTerms))
	for _, term := range criteria.SearchTerms {
		term = strings.TrimSpace(term)
		if term == "" || len([]rune(term)) > 120 {
			return errors.New("search terms must be between 1 and 120 characters")
		}
		key := strings.ToLower(term)
		if _, exists := seenTerms[key]; exists {
			return errors.New("search terms must be unique")
		}
		seenTerms[key] = struct{}{}
	}
	if (criteria.Intent == "purchase" || criteria.Intent == "schedule") && (len(criteria.RequestedItems) == 0 || len(criteria.RequestedItems) > 5) {
		return errors.New("purchase and schedule requests require one to five requested items")
	}
	seenRequestedTerms := make(map[string]struct{}, len(criteria.RequestedItems))
	for _, item := range criteria.RequestedItems {
		term := strings.TrimSpace(item.SearchTerm)
		if term == "" || len([]rune(term)) > 120 {
			return errors.New("requested item search terms must be between 1 and 120 characters")
		}
		if item.Quantity < 1 {
			return errors.New("requested item quantities must be positive whole numbers")
		}
		key := strings.ToLower(term)
		if _, exists := seenRequestedTerms[key]; exists {
			return errors.New("requested item search terms must be unique")
		}
		seenRequestedTerms[key] = struct{}{}
	}
	if criteria.MinPriceCents != nil && *criteria.MinPriceCents < 0 {
		return errors.New("min_price_cents cannot be negative")
	}
	if criteria.MaxPriceCents != nil && *criteria.MaxPriceCents < 0 {
		return errors.New("max_price_cents cannot be negative")
	}
	if criteria.MaxTotalCents != nil && *criteria.MaxTotalCents < 0 {
		return errors.New("max_total_cents cannot be negative")
	}
	if criteria.MinPriceCents != nil && criteria.MaxPriceCents != nil && *criteria.MinPriceCents > *criteria.MaxPriceCents {
		return errors.New("minimum price cannot exceed maximum price")
	}
	if criteria.Currency != nil {
		currency := strings.TrimSpace(*criteria.Currency)
		if len(currency) != 3 {
			return errors.New("currency must be a 3-letter code")
		}
		for _, char := range currency {
			if char < 'A' || (char > 'Z' && char < 'a') || char > 'z' {
				return errors.New("currency must be a 3-letter code")
			}
		}
	}
	if criteria.SortBy != "relevance" && criteria.SortBy != "price_asc" && criteria.SortBy != "price_desc" {
		return errors.New("sort_by is not supported")
	}
	return nil
}
