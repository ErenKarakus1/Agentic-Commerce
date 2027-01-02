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
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/repository"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/validations"
	"github.com/google/uuid"
)

var ErrSearchNotConfigured = errors.New("natural-language search is not configured")
var ErrPurchaseNotConfigured = errors.New("agent payment token is not configured")
var ErrAgentIdentityNotConfigured = errors.New("agent identity is not configured")
var ErrPurchaseHistorySave = errors.New("purchase succeeded but history could not be saved")
var ErrScheduledPaymentNotFound = errors.New("scheduled payment not found")
var ErrScheduledPaymentNotCancellable = errors.New("scheduled payment can no longer be cancelled")

type AgentService struct {
	parser   llm.Parser
	catalog  *ecommerceclient.Client
	payments *paymentclient.Client
	agentID  uuid.UUID
	history  *repository.PurchaseHistoryRepository
}

func NewAgentService(openAIKey, model, ecommerceURL, ecommerceAgentServiceKey, paymentProviderURL, paymentProviderInternalKey string, agentID uuid.UUID, history *repository.PurchaseHistoryRepository) *AgentService {
	return &AgentService{
		parser:   llm.NewOpenAIParser(openAIKey, model),
		catalog:  ecommerceclient.New(ecommerceURL, ecommerceAgentServiceKey),
		payments: paymentclient.New(paymentProviderURL, paymentProviderInternalKey),
		agentID:  agentID,
		history:  history,
	}
}

func (s *AgentService) CreatePurchaseWithToken(ctx context.Context, req models.CreatePurchaseRequest, requestToken string, idempotencyKey uuid.UUID) (models.PurchaseResponse, error) {
	if idempotencyKey == uuid.Nil {
		return models.PurchaseResponse{}, errors.New("idempotency key is required")
	}
	if err := validations.ValidateCreatePurchaseRequest(req); err != nil {
		return models.PurchaseResponse{}, err
	}
	req, err := s.applyNaturalLanguageConstraints(ctx, req)
	if err != nil {
		return models.PurchaseResponse{}, err
	}
	requestToken = s.resolvePaymentToken(requestToken)
	if requestToken == "" {
		return models.PurchaseResponse{}, ErrPurchaseNotConfigured
	}
	if s.agentID == uuid.Nil {
		return models.PurchaseResponse{}, ErrAgentIdentityNotConfigured
	}
	order, err := s.catalog.CreateOrder(ctx, req, idempotencyKey)
	if err != nil {
		return models.PurchaseResponse{}, err
	}
	payment, err := s.payments.CreatePayment(ctx, requestToken, order, idempotencyKey)
	if err != nil {
		if isDefinitivePaymentRejection(err) {
			if releaseErr := s.catalog.FailOrderPayment(ctx, order.ID); releaseErr != nil {
				return models.PurchaseResponse{Order: order}, fmt.Errorf("payment attempt for order %s failed: %w (could not release reserved stock: %v)", order.ID, err, releaseErr)
			}
		}
		return models.PurchaseResponse{Order: order}, fmt.Errorf("payment attempt for order %d failed: %w", order.ID, err)
	}
	purchase := models.PurchaseResponse{Order: order, Payment: payment}
	if err := s.history.Record(ctx, s.agentID, purchase); err != nil {
		return purchase, fmt.Errorf("%w: %v", ErrPurchaseHistorySave, err)
	}
	purchase.HistorySaved = true
	return purchase, nil
}

func (s *AgentService) CreateScheduledPurchase(ctx context.Context, req models.CreateScheduledPurchaseRequest) (models.ScheduledPurchaseResponse, error) {
	return s.CreateScheduledPurchaseWithToken(ctx, req, "")
}

func (s *AgentService) CreateScheduledPurchaseWithToken(ctx context.Context, req models.CreateScheduledPurchaseRequest, requestToken string) (models.ScheduledPurchaseResponse, error) {
	if err := validations.ValidateCreateScheduledPurchaseRequest(req); err != nil {
		return models.ScheduledPurchaseResponse{}, err
	}
	resolved, err := s.applyNaturalLanguageConstraints(ctx, models.CreatePurchaseRequest{
		Items: req.Items, NaturalLanguage: req.NaturalLanguage, MaxTotalCents: req.MaxTotalCents,
		MinPriceCents: req.MinPriceCents, MaxPriceCents: req.MaxPriceCents, Currency: req.Currency,
	})
	if err != nil {
		return models.ScheduledPurchaseResponse{}, err
	}
	requestToken = s.resolvePaymentToken(requestToken)
	if requestToken == "" {
		return models.ScheduledPurchaseResponse{}, ErrPurchaseNotConfigured
	}
	if s.agentID == uuid.Nil {
		return models.ScheduledPurchaseResponse{}, ErrAgentIdentityNotConfigured
	}
	order, err := s.catalog.CreateOrder(ctx, resolved, uuid.Nil)
	if err != nil {
		return models.ScheduledPurchaseResponse{}, err
	}
	payment, err := s.payments.CreateScheduledPayment(ctx, requestToken, order, req.ScheduledAt)
	if err != nil {
		if isDefinitivePaymentRejection(err) {
			if releaseErr := s.catalog.FailOrderPayment(ctx, order.ID); releaseErr != nil {
				return models.ScheduledPurchaseResponse{Order: order}, fmt.Errorf("schedule payment for order %s failed: %w (could not release reserved stock: %v)", order.ID, err, releaseErr)
			}
		}
		return models.ScheduledPurchaseResponse{Order: order}, fmt.Errorf("schedule payment for order %d failed: %w", order.ID, err)
	}
	return models.ScheduledPurchaseResponse{Order: order, Payment: payment}, nil
}

func isDefinitivePaymentRejection(err error) bool {
	var providerError *paymentclient.ProviderError
	if !errors.As(err, &providerError) {
		return false
	}
	switch providerError.Code {
	case "agent_token_invalid", "payment_per_payment_limit", "payment_total_limit", "payment_currency_mismatch":
		return true
	default:
		return false
	}
}

func (s *AgentService) resolvePaymentToken(requestToken string) string {
	return strings.TrimSpace(requestToken)
}

func (s *AgentService) applyNaturalLanguageConstraints(ctx context.Context, req models.CreatePurchaseRequest) (models.CreatePurchaseRequest, error) {
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	if strings.TrimSpace(req.NaturalLanguage) == "" {
		return req, nil
	}
	criteria, err := s.parser.ParseProductRequest(ctx, strings.TrimSpace(req.NaturalLanguage), nil)
	if errors.Is(err, llm.ErrNotConfigured) {
		return models.CreatePurchaseRequest{}, ErrSearchNotConfigured
	}
	if err != nil {
		return models.CreatePurchaseRequest{}, err
	}
	req.MaxTotalCents = stricterUpperLimit(req.MaxTotalCents, criteria.MaxTotalCents)
	req.MaxPriceCents = stricterUpperLimit(req.MaxPriceCents, criteria.MaxPriceCents)
	if criteria.MinPriceCents != nil && (req.MinPriceCents == nil || *criteria.MinPriceCents > *req.MinPriceCents) {
		req.MinPriceCents = criteria.MinPriceCents
	}
	if criteria.Currency != nil {
		if req.Currency != "" && !strings.EqualFold(req.Currency, *criteria.Currency) {
			return models.CreatePurchaseRequest{}, errors.New("natural language currency conflicts with the requested currency")
		}
		req.Currency = strings.ToUpper(*criteria.Currency)
	}
	return req, nil
}

func stricterUpperLimit(first, second *int64) *int64 {
	if first == nil {
		return second
	}
	if second == nil || *first <= *second {
		return first
	}
	return second
}

func (s *AgentService) PurchaseHistory(ctx context.Context) ([]models.PurchaseHistoryEntry, error) {
	if s.agentID == uuid.Nil {
		return nil, ErrAgentIdentityNotConfigured
	}
	return s.history.List(ctx, s.agentID, 100)
}

func (s *AgentService) ScheduledPayment(ctx context.Context, paymentID uuid.UUID) (models.Payment, error) {
	if paymentID == uuid.Nil {
		return models.Payment{}, ErrScheduledPaymentNotFound
	}
	payment, err := s.payments.GetPayment(ctx, paymentID)
	if errors.Is(err, paymentclient.ErrPaymentNotFound) {
		return models.Payment{}, ErrScheduledPaymentNotFound
	}
	if err != nil {
		return models.Payment{}, err
	}
	if payment.AgentID != s.agentID || payment.ScheduledAt == nil {
		return models.Payment{}, ErrScheduledPaymentNotFound
	}
	return payment, nil
}

func (s *AgentService) ScheduledPayments(ctx context.Context) ([]models.Payment, error) {
	if s.agentID == uuid.Nil {
		return nil, ErrAgentIdentityNotConfigured
	}
	return s.payments.ListScheduledPayments(ctx, s.agentID)
}

func (s *AgentService) CancelScheduledPayment(ctx context.Context, paymentID uuid.UUID) (models.ScheduledPaymentCancellationResponse, error) {
	if s.agentID == uuid.Nil {
		return models.ScheduledPaymentCancellationResponse{}, ErrAgentIdentityNotConfigured
	}
	if paymentID == uuid.Nil {
		return models.ScheduledPaymentCancellationResponse{}, ErrScheduledPaymentNotFound
	}
	existing, err := s.ScheduledPayment(ctx, paymentID)
	if err != nil {
		return models.ScheduledPaymentCancellationResponse{}, err
	}
	order, orderErr := s.catalog.GetOrder(ctx, existing.OrderID)
	payment, err := s.payments.CancelScheduledPayment(ctx, s.agentID, paymentID)
	if errors.Is(err, paymentclient.ErrPaymentNotFound) {
		return models.ScheduledPaymentCancellationResponse{}, ErrScheduledPaymentNotFound
	}
	if errors.Is(err, paymentclient.ErrScheduledPaymentNotCancellable) {
		return models.ScheduledPaymentCancellationResponse{}, ErrScheduledPaymentNotCancellable
	}
	if err != nil {
		return models.ScheduledPaymentCancellationResponse{}, err
	}
	response := models.ScheduledPaymentCancellationResponse{Payment: payment, StockUpdates: make([]models.ProductStockUpdate, 0)}
	if orderErr == nil {
		for _, item := range order.Items {
			product, err := s.catalog.GetProduct(ctx, item.ProductID)
			if err == nil {
				response.StockUpdates = append(response.StockUpdates, models.ProductStockUpdate{ProductID: product.ID, Stock: product.Stock})
			}
		}
	}
	return response, nil
}

func (s *AgentService) Search(ctx context.Context, req models.SearchRequest) (models.SearchResponse, error) {
	if err := validations.ValidateSearchRequest(req); err != nil {
		return models.SearchResponse{}, err
	}
	var history []models.PurchaseHistoryEntry
	var err error
	if refersToPurchaseHistory(req.Request) && s.agentID != uuid.Nil {
		history, err = s.history.List(ctx, s.agentID, 100)
		if err != nil {
			return models.SearchResponse{}, err
		}
	}
	var criteria models.SearchCriteria
	if parser, ok := s.parser.(interface {
		ParseProductRequestWithTimeZone(context.Context, string, []models.PurchaseHistoryEntry, string) (models.SearchCriteria, error)
	}); ok && req.TimeZone != "" {
		criteria, err = parser.ParseProductRequestWithTimeZone(ctx, strings.TrimSpace(req.Request), history, req.TimeZone)
	} else {
		criteria, err = s.parser.ParseProductRequest(ctx, strings.TrimSpace(req.Request), history)
	}
	if errors.Is(err, llm.ErrNotConfigured) {
		return models.SearchResponse{}, ErrSearchNotConfigured
	}
	if err != nil {
		return models.SearchResponse{}, err
	}
	criteria = resolveHistoryReferences(criteria, req.Request, history)
	if criteria.Intent == "history" {
		return models.SearchResponse{
			Criteria:        criteria,
			Results:         []models.MatchedProduct{},
			PurchaseHistory: matchingPurchaseHistory(history, criteria.SearchTerms, criteria.Quantity),
		}, nil
	}

	shops, err := s.catalog.ListShops(ctx)
	if err != nil {
		return models.SearchResponse{}, err
	}
	shopNames := make(map[uuid.UUID]string, len(shops))
	for _, shop := range shops {
		shopNames[shop.ID] = shop.Name
	}
	var shopID *uuid.UUID
	if criteria.ShopName != nil {
		matchedID := uuid.Nil
		for _, shop := range shops {
			if strings.Contains(strings.ToLower(shop.Name), strings.ToLower(*criteria.ShopName)) {
				matchedID = shop.ID
				break
			}
		}
		if matchedID == uuid.Nil {
			return models.SearchResponse{Criteria: criteria, Results: []models.MatchedProduct{}}, nil
		}
		shopID = &matchedID
	}

	terms := criteria.SearchTerms
	if len(criteria.RequestedItems) > 0 {
		terms = make([]string, 0, len(criteria.RequestedItems))
		for _, item := range criteria.RequestedItems {
			terms = append(terms, item.SearchTerm)
		}
	}
	if criteria.Intent != "compare" && len(criteria.RequestedItems) == 0 {
		terms = terms[:1]
	}
	productsByTerm := make(map[string]map[uuid.UUID]models.Product, len(terms))
	for _, term := range terms {
		matchedProducts := make(map[uuid.UUID]models.Product)
		for _, variant := range productSearchVariants(term) {
			products, err := s.catalog.SearchProducts(ctx, variant, shopID)
			if err != nil {
				return models.SearchResponse{}, err
			}
			for _, product := range products {
				if !productMatchesCriteria(product, criteria, term) {
					continue
				}
				matchedProducts[product.ID] = product
			}
		}
		productsByTerm[term] = matchedProducts
	}
	missingTerms := make([]string, 0)
	for _, term := range terms {
		if len(productsByTerm[term]) == 0 {
			missingTerms = append(missingTerms, term)
		}
	}
	if resolver, ok := s.parser.(llm.CatalogProductResolver); ok && len(missingTerms) > 0 {
		catalogProducts, catalogErr := s.catalog.SearchProducts(ctx, "", shopID)
		if catalogErr == nil {
			productsByCatalogID := make(map[uuid.UUID]models.Product, len(catalogProducts))
			for _, product := range catalogProducts {
				productsByCatalogID[product.ID] = product
			}
			for _, term := range missingTerms {
				productIDs, resolveErr := resolver.ResolveProductMatches(ctx, term, catalogProducts)
				if resolveErr != nil {
					continue
				}
				for _, productID := range productIDs {
					product, exists := productsByCatalogID[productID]
					if !exists {
						continue
					}
					if !productMatchesCriteria(product, criteria, term) {
						continue
					}
					if productsByTerm[term] == nil {
						productsByTerm[term] = make(map[uuid.UUID]models.Product)
					}
					productsByTerm[term][productID] = product
				}
			}
		}
	}

	results := make([]models.MatchedProduct, 0)
	for _, term := range terms {
		for _, product := range productsByTerm[term] {
			results = append(results, models.MatchedProduct{Product: product, ShopName: shopNames[product.ShopID], MatchedTerm: term})
		}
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
	searchResponse := models.SearchResponse{Criteria: criteria, Results: results}
	if len(criteria.RequestedItems) > 0 {
		matchedTerms := make(map[string]struct{}, len(results))
		for _, result := range results {
			matchedTerms[strings.ToLower(result.MatchedTerm)] = struct{}{}
		}
		for _, item := range criteria.RequestedItems {
			if _, ok := matchedTerms[strings.ToLower(item.SearchTerm)]; !ok {
				searchResponse.UnmatchedItems = append(searchResponse.UnmatchedItems, item)
			}
		}
	}
	comparePurchaseCandidates := (criteria.Intent == "purchase" || criteria.Intent == "schedule") && len(criteria.RequestedItems) > 1 && requestsSingleBestCandidate(req.Request)
	if (criteria.Intent == "compare" || ((criteria.Intent == "purchase" || criteria.Intent == "schedule") && len(criteria.RequestedItems) <= 1) || comparePurchaseCandidates) && len(results) >= 2 {
		if comparer, ok := s.parser.(llm.Comparer); ok {
			comparisonCandidates := uniqueMatchedProducts(results)
			if len(comparisonCandidates) < 2 {
				return searchResponse, nil
			}
			comparison, err := comparer.CompareProducts(ctx, req.Request, comparisonCandidates)
			if err != nil {
				return models.SearchResponse{}, err
			}
			searchResponse.Comparison = &comparison
		}
	}
	return searchResponse, nil
}

func requestsSingleBestCandidate(request string) bool {
	text := strings.ToLower(request)
	return strings.Contains(text, "best") && (strings.Contains(text, "compare") || strings.Contains(text, "recommend"))
}

func productMatchesCriteria(product models.Product, criteria models.SearchCriteria, term string) bool {
	if criteria.MinPriceCents != nil && product.PriceCents < *criteria.MinPriceCents {
		return false
	}
	if criteria.MaxPriceCents != nil && product.PriceCents > *criteria.MaxPriceCents {
		return false
	}
	if criteria.MaxTotalCents != nil {
		quantity := criteria.Quantity
		for _, requested := range criteria.RequestedItems {
			if strings.EqualFold(requested.SearchTerm, term) {
				quantity = requested.Quantity
				break
			}
		}
		if quantity < 1 {
			quantity = 1
		}
		if product.PriceCents > *criteria.MaxTotalCents/int64(quantity) {
			return false
		}
	}
	if criteria.Currency != nil && !strings.EqualFold(product.Currency, *criteria.Currency) {
		return false
	}
	if criteria.InStockOnly && product.Stock == 0 {
		return false
	}
	return true
}

func uniqueMatchedProducts(products []models.MatchedProduct) []models.MatchedProduct {
	unique := make([]models.MatchedProduct, 0, len(products))
	seen := make(map[uuid.UUID]struct{}, len(products))
	for _, product := range products {
		if _, exists := seen[product.Product.ID]; exists {
			continue
		}
		seen[product.Product.ID] = struct{}{}
		unique = append(unique, product)
	}
	return unique
}

func resolveHistoryRankedItems(criteria models.SearchCriteria, history []models.PurchaseHistoryEntry) models.SearchCriteria {
	if (criteria.Intent != "purchase" && criteria.Intent != "schedule") || len(history) == 0 {
		return criteria
	}
	for i := range criteria.RequestedItems {
		phrase := strings.ToLower(criteria.RequestedItems[i].SearchTerm)
		direction := 0
		for _, marker := range []string{"most expensive", "priciest", "highest priced", "highest price"} {
			if strings.Contains(phrase, marker) {
				direction = 1
				break
			}
		}
		if direction == 0 {
			for _, marker := range []string{"cheapest", "least expensive", "lowest priced", "lowest price"} {
				if strings.Contains(phrase, marker) {
					direction = -1
					break
				}
			}
		}
		if direction == 0 {
			continue
		}

		categoryTerms := historicalCategoryTerms(phrase)
		var chosenName string
		var chosenPrice int64
		found := false
		for _, entry := range history {
			for _, item := range entry.Items {
				name := strings.TrimSpace(item.ProductName)
				if name == "" || !historicalCategoryMatches(name, categoryTerms) {
					continue
				}
				price := item.UnitPriceCents
				if price == 0 && item.Quantity > 0 {
					price = item.SubtotalCents / int64(item.Quantity)
				}
				if !found || (direction > 0 && price > chosenPrice) || (direction < 0 && price < chosenPrice) {
					chosenName, chosenPrice, found = name, price, true
				}
			}
		}
		if found {
			criteria.RequestedItems[i].SearchTerm = chosenName
		}
	}
	if len(criteria.RequestedItems) > 0 {
		criteria.SearchTerms = make([]string, 0, len(criteria.RequestedItems))
		for _, item := range criteria.RequestedItems {
			criteria.SearchTerms = append(criteria.SearchTerms, item.SearchTerm)
		}
	}
	return criteria
}

func resolveHistoryReferences(criteria models.SearchCriteria, requestText string, history []models.PurchaseHistoryEntry) models.SearchCriteria {
	criteria = resolveHistoryRankedItems(criteria, history)
	if len(history) == 0 || !refersToPurchaseHistory(requestText) {
		return criteria
	}
	request := strings.ToLower(requestText)
	lastReference := strings.Contains(request, "last time") || strings.Contains(request, "the one i bought") || strings.Contains(request, "the one i purchased")
	if !lastReference {
		return criteria
	}
	categoryTerms := historicalCategoryTerms(request)
	for _, entry := range history {
		for _, item := range entry.Items {
			name := strings.TrimSpace(item.ProductName)
			if name == "" || !historicalCategoryMatches(name, categoryTerms) {
				continue
			}
			if len(criteria.RequestedItems) > 0 {
				requestedIndex := 0
				for i, requested := range criteria.RequestedItems {
					if historicalCategoryMatches(requested.SearchTerm, categoryTerms) {
						requestedIndex = i
						break
					}
				}
				criteria.RequestedItems[requestedIndex].SearchTerm = name
				criteria.SearchTerms = make([]string, 0, len(criteria.RequestedItems))
				for _, requested := range criteria.RequestedItems {
					criteria.SearchTerms = append(criteria.SearchTerms, requested.SearchTerm)
				}
			} else {
				criteria.SearchTerms = []string{name}
			}
			return criteria
		}
	}
	return criteria
}

func historicalCategoryTerms(phrase string) []string {
	ignored := map[string]struct{}{
		"most": {}, "expensive": {}, "priciest": {}, "highest": {}, "priced": {}, "price": {},
		"cheapest": {}, "least": {}, "lowest": {}, "previously": {}, "previous": {}, "purchased": {},
		"purchase": {}, "purchases": {}, "bought": {}, "buy": {}, "last": {}, "time": {}, "the": {},
		"i": {}, "my": {}, "of": {}, "a": {}, "an": {}, "one": {}, "that": {}, "was": {}, "were": {},
		"have": {}, "did": {}, "ever": {}, "item": {}, "items": {}, "product": {}, "products": {},
		"find": {}, "show": {}, "list": {}, "compare": {}, "same": {}, "like": {}, "similar": {},
		"best": {}, "good": {}, "kind": {}, "type": {}, "again": {}, "order": {}, "get": {},
	}
	terms := make([]string, 0)
	for _, word := range strings.FieldsFunc(phrase, func(r rune) bool { return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) }) {
		if _, skip := ignored[word]; !skip && len(word) > 1 {
			terms = append(terms, word)
		}
	}
	return terms
}

func historicalCategoryMatches(productName string, terms []string) bool {
	name := strings.ToLower(productName)
	for _, term := range terms {
		matched := strings.Contains(name, term)
		if term == "pan" || term == "pans" || term == "skillet" || term == "skillets" {
			matched = matched || strings.Contains(name, "pan") || strings.Contains(name, "skillet")
		}
		if !matched {
			return false
		}
	}
	return true
}

func matchingPurchaseHistory(history []models.PurchaseHistoryEntry, terms []string, limit int) []models.PurchaseHistoryResult {
	if limit < 1 {
		limit = 5
	}
	if limit > 100 {
		limit = 100
	}
	variants := make([]string, 0, len(terms)*2)
	for _, term := range terms {
		for _, variant := range productSearchVariants(term) {
			variant = strings.ToLower(strings.TrimSpace(variant))
			if variant != "" {
				variants = append(variants, variant)
			}
		}
	}

	matches := make([]models.PurchaseHistoryResult, 0, limit)
	for _, entry := range history {
		items := make([]models.PurchaseHistoryProduct, 0)
		for _, item := range entry.Items {
			name := strings.ToLower(strings.TrimSpace(item.ProductName))
			matched := len(variants) == 0
			for _, variant := range variants {
				if strings.Contains(name, variant) {
					matched = true
					break
				}
			}
			if matched {
				items = append(items, models.PurchaseHistoryProduct{
					ProductName:   item.ProductName,
					Quantity:      item.Quantity,
					SubtotalCents: item.SubtotalCents,
				})
			}
		}
		if len(items) == 0 {
			continue
		}
		matches = append(matches, models.PurchaseHistoryResult{
			OrderID:     entry.OrderID,
			Currency:    entry.Currency,
			PurchasedAt: entry.PurchasedAt,
			IsDemo:      entry.IsDemo,
			Items:       items,
		})
		if len(matches) == limit {
			break
		}
	}
	return matches
}

func productSearchVariants(term string) []string {
	term = strings.TrimSpace(term)
	variants := []string{term}
	words := strings.Fields(term)
	if len(words) == 0 {
		return variants
	}
	last := words[len(words)-1]
	lowerLast := strings.ToLower(last)
	singular := last
	if strings.HasSuffix(lowerLast, "ies") && len(last) > 3 {
		singular = last[:len(last)-3] + "y"
	} else if strings.HasSuffix(lowerLast, "s") && !strings.HasSuffix(lowerLast, "ss") && !strings.HasSuffix(lowerLast, "us") && !strings.HasSuffix(lowerLast, "is") && len(last) > 3 {
		singular = last[:len(last)-1]
	}
	if singular != last {
		normalized := append([]string(nil), words...)
		normalized[len(normalized)-1] = singular
		variants = append(variants, strings.Join(normalized, " "))
	}
	return variants
}

func refersToPurchaseHistory(request string) bool {
	request = strings.ToLower(request)
	for _, phrase := range []string{"usual", "last time", "previous", "before", "bought", "purchased", "my last", "same as"} {
		if strings.Contains(request, phrase) {
			return true
		}
	}
	return false
}
