package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrShopNotFound = errors.New("shop not found")

type CatalogRepository struct{ pool *pgxpool.Pool }

func NewCatalogRepository(pool *pgxpool.Pool) *CatalogRepository {
	return &CatalogRepository{pool: pool}
}

func (r *CatalogRepository) ListShops(ctx context.Context) ([]models.Shop, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, name, description, created_at FROM shops ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	shops := make([]models.Shop, 0)
	for rows.Next() {
		var shop models.Shop
		if err := rows.Scan(&shop.ID, &shop.Name, &shop.Description, &shop.CreatedAt); err != nil {
			return nil, err
		}
		shops = append(shops, shop)
	}
	return shops, rows.Err()
}

func (r *CatalogRepository) CreateShop(ctx context.Context, req models.CreateShopRequest) (models.Shop, error) {
	var shop models.Shop
	err := r.pool.QueryRow(ctx, `
INSERT INTO shops(name, description) VALUES ($1, $2)
RETURNING id, name, description, created_at`, strings.TrimSpace(req.Name), strings.TrimSpace(req.Description)).
		Scan(&shop.ID, &shop.Name, &shop.Description, &shop.CreatedAt)
	return shop, err
}

func (r *CatalogRepository) ListProducts(ctx context.Context, shopID int64, query string) ([]models.Product, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, shop_id, name, description, price_cents, currency, stock, created_at
FROM products
WHERE ($1 = 0 OR shop_id = $1)
  AND ($2 = '' OR name ILIKE '%' || $2 || '%' OR description ILIKE '%' || $2 || '%')
ORDER BY name, id`, shopID, strings.TrimSpace(query))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]models.Product, 0)
	for rows.Next() {
		var product models.Product
		if err := rows.Scan(&product.ID, &product.ShopID, &product.Name, &product.Description, &product.PriceCents, &product.Currency, &product.Stock, &product.CreatedAt); err != nil {
			return nil, err
		}
		products = append(products, product)
	}
	return products, rows.Err()
}

func (r *CatalogRepository) CreateProduct(ctx context.Context, req models.CreateProductRequest) (models.Product, error) {
	var product models.Product
	err := r.pool.QueryRow(ctx, `
INSERT INTO products(shop_id, name, description, price_cents, currency, stock)
SELECT id, $2, $3, $4, upper($5), $6 FROM shops WHERE id = $1
RETURNING id, shop_id, name, description, price_cents, currency, stock, created_at`,
		req.ShopID, strings.TrimSpace(req.Name), strings.TrimSpace(req.Description), req.PriceCents, strings.TrimSpace(req.Currency), req.Stock).
		Scan(&product.ID, &product.ShopID, &product.Name, &product.Description, &product.PriceCents, &product.Currency, &product.Stock, &product.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Product{}, ErrShopNotFound
	}
	return product, err
}
