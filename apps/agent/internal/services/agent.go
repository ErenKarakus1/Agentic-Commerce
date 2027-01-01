package services

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/ecommerceclient"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/llm"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/paymentclient"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/validations"
)

var ErrSearchNotConfigured = errors.New("natural-language search is not configured")
var ErrPurchaseNotConfigured = errors.New("agent payment token is not configured")

type AgentService struct {
	parser       llm.Parser
	catalog      *ecommerceclient.Client
	payments     *paymentclient.Client
	paymentToken string
}

func NewAgentService(openAIKey, model, ecommerceURL, paymentProviderURL, paymentToken string) *AgentService {
	return &AgentService{
		parser:       llm.NewOpenAIParser(openAIKey, model),
		catalog:      ecommerceclient.New(ecommerceURL),
		payments:     paymentclient.New(paymentProviderURL),
		paymentToken: paymentToken,
	}
}

func (s *AgentService) CreatePurchase(ctx context.Context, req models.CreatePurchaseRequest) (models.PurchaseResponse, error) {
	if err := validations.ValidateCreatePurchaseRequest(req); err != nil {
		return models.PurchaseResponse{}, err
	}
	if strings.TrimSpace(s.paymentToken) == "" {
		return models.PurchaseResponse{}, ErrPurchaseNotConfigured
	}
	order, err := s.catalog.CreateOrder(ctx, req)
	if err != nil {
		return models.PurchaseResponse{}, err
	}
	payment, err := s.payments.CreatePayment(ctx, s.paymentToken, order)
	if err != nil {
		return models.PurchaseResponse{Order: order}, fmt.Errorf("payment attempt for order %d failed: %w", order.ID, err)
	}
	return models.PurchaseResponse{Order: order, Payment: payment}, nil
}

func (s *AgentService) Search(ctx context.Context, req models.SearchRequest) (models.SearchResponse, error) {
	if err := validations.ValidateSearchRequest(req); err != nil {
		return models.SearchResponse{}, err
	}
	criteria, err := s.parser.ParseProductRequest(ctx, strings.TrimSpace(req.Request))
	if errors.Is(err, llm.ErrNotConfigured) {
		return models.SearchResponse{}, ErrSearchNotConfigured
	}
	if err != nil {
		return models.SearchResponse{}, err
	}

	shops, err := s.catalog.ListShops(ctx)
	if err != nil {
		return models.SearchResponse{}, err
	}
	shopNames := make(map[int64]string, len(shops))
	for _, shop := range shops {
		shopNames[shop.ID] = shop.Name
	}
	var shopID *int64
	if criteria.ShopName != nil {
		matchedID := int64(0)
		for _, shop := range shops {
			if strings.Contains(strings.ToLower(shop.Name), strings.ToLower(*criteria.ShopName)) {
				matchedID = shop.ID
				break
			}
		}
		if matchedID == 0 {
			return models.SearchResponse{Criteria: criteria, Results: []models.MatchedProduct{}}, nil
		}
		shopID = &matchedID
	}

	terms := criteria.SearchTerms
	if criteria.Intent == "search" {
		terms = terms[:1]
	}
	productsByID := make(map[int64]models.Product)
	matchedTermByID := make(map[int64]string)
	matchCountByID := make(map[int64]int)
	for _, term := range terms {
		products, err := s.catalog.SearchProducts(ctx, term, shopID)
		if err != nil {
			return models.SearchResponse{}, err
		}
		for _, product := range products {
			if criteria.MinPriceCents != nil && product.PriceCents < *criteria.MinPriceCents {
				continue
			}
			if criteria.MaxPriceCents != nil && product.PriceCents > *criteria.MaxPriceCents {
				continue
			}
			if criteria.Currency != nil && !strings.EqualFold(product.Currency, *criteria.Currency) {
				continue
			}
			if criteria.InStockOnly && product.Stock == 0 {
				continue
			}
			if _, exists := productsByID[product.ID]; !exists {
				productsByID[product.ID] = product
				matchedTermByID[product.ID] = term
			}
			matchCountByID[product.ID]++
		}
	}

	results := make([]models.MatchedProduct, 0, len(productsByID))
	for id, product := range productsByID {
		if criteria.Intent == "search" && matchCountByID[id] != len(terms) {
			continue
		}
		matchedTerm := matchedTermByID[id]
		if criteria.Intent == "search" {
			matchedTerm = strings.Join(terms, " ")
		}
		results = append(results, models.MatchedProduct{Product: product, ShopName: shopNames[product.ShopID], MatchedTerm: matchedTerm})
	}
	sort.SliceStable(results, func(i, j int) bool {
		if criteria.SortBy == "price_asc" {
			if results[i].Product.PriceCents != results[j].Product.PriceCents {
				return results[i].Product.PriceCents < results[j].Product.PriceCents
			}
			return results[i].Product.Name < results[j].Product.Name
		}
		if criteria.SortBy == "price_desc" {
			if results[i].Product.PriceCents != results[j].Product.PriceCents {
				return results[i].Product.PriceCents > results[j].Product.PriceCents
			}
			return results[i].Product.Name < results[j].Product.Name
		}
		if results[i].MatchedTerm != results[j].MatchedTerm {
			return results[i].MatchedTerm < results[j].MatchedTerm
		}
		return results[i].Product.Name < results[j].Product.Name
	})
	if len(results) > 100 {
		results = results[:100]
	}
	return models.SearchResponse{Criteria: criteria, Results: results}, nil
}
