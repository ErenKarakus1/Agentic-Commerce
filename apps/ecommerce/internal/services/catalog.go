package services

import (
	"context"
	"errors"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/models"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/repository"
	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/validations"
	"github.com/google/uuid"
)

type CatalogService struct{ repository *repository.CatalogRepository }

func NewCatalogService(repository *repository.CatalogRepository) *CatalogService {
	return &CatalogService{repository: repository}
}

func (s *CatalogService) ListShops(ctx context.Context) ([]models.Shop, error) {
	return s.repository.ListShops(ctx)
}

func (s *CatalogService) GetShop(ctx context.Context, shopID uuid.UUID) (models.Shop, error) {
	return s.repository.GetShop(ctx, shopID)
}

func (s *CatalogService) CreateShop(ctx context.Context, req models.CreateShopRequest) (models.Shop, error) {
	if err := validations.ValidateCreateShopRequest(req); err != nil {
		return models.Shop{}, err
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	return s.repository.CreateShop(ctx, req)
}

func (s *CatalogService) ListProducts(ctx context.Context, shopID uuid.UUID, query string, includeArchived bool) ([]models.Product, error) {
	return s.repository.ListProducts(ctx, shopID, query, includeArchived)
}

func (s *CatalogService) GetProduct(ctx context.Context, productID uuid.UUID) (models.Product, error) {
	return s.repository.GetProduct(ctx, productID)
}

func (s *CatalogService) CreateProduct(ctx context.Context, req models.CreateProductRequest) (models.Product, error) {
	if err := validations.ValidateCreateProductRequest(req); err != nil {
		return models.Product{}, err
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	return s.repository.CreateProduct(ctx, req)
}

func (s *CatalogService) UpdateProduct(ctx context.Context, productID uuid.UUID, req models.UpdateProductRequest) (models.Product, error) {
	if productID == uuid.Nil {
		return models.Product{}, errors.New("product id is required")
	}
	if err := validations.ValidateUpdateProductRequest(req); err != nil {
		return models.Product{}, err
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	return s.repository.UpdateProduct(ctx, productID, req)
}

func (s *CatalogService) ArchiveProduct(ctx context.Context, productID uuid.UUID) error {
	if productID == uuid.Nil {
		return errors.New("product id is required")
	}
	return s.repository.ArchiveProduct(ctx, productID)
}

func (s *CatalogService) CreateOrder(ctx context.Context, req models.CreateOrderRequest, idempotencyKey uuid.UUID) (models.Order, error) {
	if err := validations.ValidateCreateOrderRequest(req); err != nil {
		return models.Order{}, err
	}
	return s.repository.CreateOrder(ctx, req, idempotencyKey)
}

func (s *CatalogService) ConfirmOrderPayment(ctx context.Context, orderID uuid.UUID, req models.PaymentConfirmationRequest) error {
	if orderID == uuid.Nil {
		return errors.New("order_id is required")
	}
	if err := validations.ValidatePaymentConfirmationRequest(req); err != nil {
		return err
	}
	return s.repository.ConfirmOrderPayment(ctx, orderID, req)
}

func (s *CatalogService) FailOrderPayment(ctx context.Context, orderID uuid.UUID) error {
	if orderID == uuid.Nil {
		return errors.New("order_id is required")
	}
	return s.repository.FailOrderPayment(ctx, orderID)
}

func (s *CatalogService) CancelOrderPayment(ctx context.Context, orderID uuid.UUID) error {
	if orderID == uuid.Nil {
		return errors.New("order_id is required")
	}
	return s.repository.CancelOrderPayment(ctx, orderID)
}

func (s *CatalogService) GetOrderPaymentDetails(ctx context.Context, orderID uuid.UUID) (models.OrderPaymentDetails, error) {
	if orderID == uuid.Nil {
		return models.OrderPaymentDetails{}, errors.New("order_id is required")
	}
	return s.repository.GetOrderPaymentDetails(ctx, orderID)
}

func (s *CatalogService) GetOrder(ctx context.Context, orderID uuid.UUID) (models.Order, error) {
	if orderID == uuid.Nil {
		return models.Order{}, errors.New("order id is required")
	}
	return s.repository.GetOrder(ctx, orderID)
}
