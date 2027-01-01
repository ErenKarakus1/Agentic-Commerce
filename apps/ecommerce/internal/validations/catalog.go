package validations

import (
	"errors"
	"strings"
	"unicode"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/models"
	"github.com/google/uuid"
)

func ValidateCreateShopRequest(req models.CreateShopRequest) error {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return errors.New("shop name is required")
	}
	if len([]rune(name)) > 120 {
		return errors.New("shop name must be at most 120 characters")
	}
	if len([]rune(req.Description)) > 2000 {
		return errors.New("shop description must be at most 2000 characters")
	}
	return nil
}

func ValidateCreateProductRequest(req models.CreateProductRequest) error {
	if req.ShopID == uuid.Nil {
		return errors.New("shop_id is required")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return errors.New("product name is required")
	}
	if len([]rune(name)) > 160 {
		return errors.New("product name must be at most 160 characters")
	}
	if len([]rune(req.Description)) > 4000 {
		return errors.New("product description must be at most 4000 characters")
	}
	if req.PriceCents <= 0 {
		return errors.New("price_cents must be positive")
	}
	if len(req.Currency) != 3 || !isASCIIAlpha(req.Currency) {
		return errors.New("currency must be a 3-letter code")
	}
	if req.Stock < 0 {
		return errors.New("stock cannot be negative")
	}
	return nil
}

func ValidateUpdateProductRequest(req models.UpdateProductRequest) error {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return errors.New("product name is required")
	}
	if len([]rune(name)) > 160 {
		return errors.New("product name must be at most 160 characters")
	}
	if len([]rune(req.Description)) > 4000 {
		return errors.New("product description must be at most 4000 characters")
	}
	if req.PriceCents <= 0 {
		return errors.New("price_cents must be positive")
	}
	if len(req.Currency) != 3 || !isASCIIAlpha(req.Currency) {
		return errors.New("currency must be a 3-letter code")
	}
	if req.Stock < 0 {
		return errors.New("stock cannot be negative")
	}
	return nil
}

func ValidateCreateOrderRequest(req models.CreateOrderRequest) error {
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
	if req.Currency != "" && (len(req.Currency) != 3 || !isASCIIAlpha(req.Currency)) {
		return errors.New("currency must be a 3-letter code")
	}
	if len(req.Items) == 0 {
		return errors.New("order must contain at least one item")
	}
	if len(req.Items) > 50 {
		return errors.New("order cannot contain more than 50 items")
	}
	seen := make(map[uuid.UUID]struct{}, len(req.Items))
	for _, item := range req.Items {
		if item.ProductID == uuid.Nil {
			return errors.New("product_id is required")
		}
		if item.Quantity < 1 || item.Quantity > 9999 {
			return errors.New("quantity must be between 1 and 9999")
		}
		if _, exists := seen[item.ProductID]; exists {
			return errors.New("each product may appear only once in an order")
		}
		seen[item.ProductID] = struct{}{}
	}
	return nil
}

func ValidatePaymentConfirmationRequest(req models.PaymentConfirmationRequest) error {
	if req.PaymentReference == uuid.Nil {
		return errors.New("payment_reference is required")
	}
	if req.AmountCents <= 0 {
		return errors.New("amount_cents must be positive")
	}
	if len(req.Currency) != 3 || !isASCIIAlpha(req.Currency) {
		return errors.New("currency must be a 3-letter code")
	}
	return nil
}

func isASCIIAlpha(value string) bool {
	for _, r := range value {
		if r > unicode.MaxASCII || !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}
