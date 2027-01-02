package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/ecommerce/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrShopNotFound = errors.New("shop not found")
var ErrProductNotFound = errors.New("product not found")
var ErrInsufficientStock = errors.New("insufficient stock")
var ErrMixedCurrency = errors.New("products in one order must use the same currency")
var ErrOrderNotFound = errors.New("order not found")
var ErrOrderNotPayable = errors.New("order is not awaiting payment")
var ErrOrderPaymentNotPending = errors.New("order payment is not pending")
var ErrPaymentAmountMismatch = errors.New("payment amount does not match order total")
var ErrPaymentReferenceConflict = errors.New("payment reference is already associated with another order")
var ErrOrderBudgetExceeded = errors.New("order total exceeds requested budget")
var ErrOrderConstraintViolation = errors.New("order does not satisfy the requested constraints")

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

func (r *CatalogRepository) GetShop(ctx context.Context, shopID uuid.UUID) (models.Shop, error) {
	var shop models.Shop
	err := r.pool.QueryRow(ctx, `
SELECT id, name, description, created_at
FROM shops WHERE id = $1`, shopID).
		Scan(&shop.ID, &shop.Name, &shop.Description, &shop.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Shop{}, ErrShopNotFound
	}
	return shop, err
}

func (r *CatalogRepository) CreateShop(ctx context.Context, req models.CreateShopRequest) (models.Shop, error) {
	var shop models.Shop
	err := r.pool.QueryRow(ctx, `
INSERT INTO shops(name, description) VALUES ($1, $2)
RETURNING id, name, description, created_at`, strings.TrimSpace(req.Name), strings.TrimSpace(req.Description)).
		Scan(&shop.ID, &shop.Name, &shop.Description, &shop.CreatedAt)
	return shop, err
}

func (r *CatalogRepository) ListProducts(ctx context.Context, shopID uuid.UUID, query string, includeArchived bool) ([]models.Product, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, shop_id, name, description, price_cents, currency, stock, created_at, active
FROM products
WHERE ($2 OR active)
  AND ($1 = '00000000-0000-0000-0000-000000000000'::uuid OR shop_id = $1)
  AND ($3 = '' OR name ILIKE '%' || $3 || '%' OR description ILIKE '%' || $3 || '%')
ORDER BY name, id`, shopID, includeArchived, strings.TrimSpace(query))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	products := make([]models.Product, 0)
	for rows.Next() {
		var product models.Product
		if err := rows.Scan(&product.ID, &product.ShopID, &product.Name, &product.Description, &product.PriceCents, &product.Currency, &product.Stock, &product.CreatedAt, &product.Active); err != nil {
			return nil, err
		}
		products = append(products, product)
	}
	return products, rows.Err()
}

func (r *CatalogRepository) GetProduct(ctx context.Context, productID uuid.UUID) (models.Product, error) {
	var product models.Product
	err := r.pool.QueryRow(ctx, `
SELECT id, shop_id, name, description, price_cents, currency, stock, created_at, active
FROM products WHERE id = $1 AND active`, productID).
		Scan(&product.ID, &product.ShopID, &product.Name, &product.Description, &product.PriceCents, &product.Currency, &product.Stock, &product.CreatedAt, &product.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Product{}, ErrProductNotFound
	}
	return product, err
}

func (r *CatalogRepository) CreateProduct(ctx context.Context, req models.CreateProductRequest) (models.Product, error) {
	var product models.Product
	err := r.pool.QueryRow(ctx, `
INSERT INTO products(shop_id, name, description, price_cents, currency, stock)
SELECT id, $2, $3, $4, upper($5), $6 FROM shops WHERE id = $1
RETURNING id, shop_id, name, description, price_cents, currency, stock, created_at, active`,
		req.ShopID, strings.TrimSpace(req.Name), strings.TrimSpace(req.Description), req.PriceCents, strings.TrimSpace(req.Currency), req.Stock).
		Scan(&product.ID, &product.ShopID, &product.Name, &product.Description, &product.PriceCents, &product.Currency, &product.Stock, &product.CreatedAt, &product.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Product{}, ErrShopNotFound
	}
	return product, err
}

func (r *CatalogRepository) UpdateProduct(ctx context.Context, productID uuid.UUID, req models.UpdateProductRequest) (models.Product, error) {
	var product models.Product
	err := r.pool.QueryRow(ctx, `
UPDATE products
SET name = $2, description = $3, price_cents = $4, currency = upper($5), stock = $6, active = COALESCE($7, active)
WHERE id = $1
RETURNING id, shop_id, name, description, price_cents, trim(currency), stock, created_at, active`,
		productID, strings.TrimSpace(req.Name), strings.TrimSpace(req.Description), req.PriceCents, strings.TrimSpace(req.Currency), req.Stock, req.Active).
		Scan(&product.ID, &product.ShopID, &product.Name, &product.Description, &product.PriceCents, &product.Currency, &product.Stock, &product.CreatedAt, &product.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Product{}, ErrProductNotFound
	}
	return product, err
}

func (r *CatalogRepository) ArchiveProduct(ctx context.Context, productID uuid.UUID) error {
	command, err := r.pool.Exec(ctx, `UPDATE products SET active = false WHERE id = $1`, productID)
	if err != nil {
		return err
	}
	if command.RowsAffected() == 0 {
		return ErrProductNotFound
	}
	return nil
}

func (r *CatalogRepository) CreateOrder(ctx context.Context, req models.CreateOrderRequest, idempotencyKey uuid.UUID) (models.Order, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Order{}, err
	}
	defer tx.Rollback(ctx)
	var persistedIdempotencyKey any
	var persistedRequestHash any
	if idempotencyKey != uuid.Nil {
		encoded, err := json.Marshal(req)
		if err != nil {
			return models.Order{}, err
		}
		digest := sha256.Sum256(encoded)
		requestHash := hex.EncodeToString(digest[:])
		persistedIdempotencyKey = idempotencyKey
		persistedRequestHash = requestHash
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, idempotencyKey.String()); err != nil {
			return models.Order{}, err
		}
		var existingHash string
		var existingID uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id, idempotency_request_hash FROM orders WHERE idempotency_key = $1`, idempotencyKey).Scan(&existingID, &existingHash)
		if err == nil {
			if existingHash != requestHash {
				return models.Order{}, ErrIdempotencyConflict
			}
			return loadOrder(ctx, tx, existingID)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return models.Order{}, err
		}
	}

	productIDs := make([]uuid.UUID, 0, len(req.Items))
	for _, item := range req.Items {
		productIDs = append(productIDs, item.ProductID)
	}
	lockIDs := append([]uuid.UUID(nil), productIDs...)
	sort.Slice(lockIDs, func(i, j int) bool { return lockIDs[i].String() < lockIDs[j].String() })

	rows, err := tx.Query(ctx, `
SELECT id, shop_id, name, price_cents, trim(currency), stock
FROM products
WHERE id = ANY($1::uuid[]) AND active
ORDER BY id
FOR UPDATE`, lockIDs)
	if err != nil {
		return models.Order{}, err
	}
	type lockedProduct struct {
		id, shopID     uuid.UUID
		priceCents     int64
		name, currency string
		stock          int
	}
	locked := make(map[uuid.UUID]lockedProduct, len(req.Items))
	for rows.Next() {
		var product lockedProduct
		if err := rows.Scan(&product.id, &product.shopID, &product.name, &product.priceCents, &product.currency, &product.stock); err != nil {
			rows.Close()
			return models.Order{}, err
		}
		locked[product.id] = product
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return models.Order{}, err
	}
	rows.Close()
	if len(locked) != len(req.Items) {
		return models.Order{}, ErrProductNotFound
	}

	currency := ""
	total := int64(0)
	orderItems := make([]models.OrderItem, 0, len(req.Items))
	for _, requested := range req.Items {
		product := locked[requested.ProductID]
		if (req.MinPriceCents != nil && product.priceCents < *req.MinPriceCents) || (req.MaxPriceCents != nil && product.priceCents > *req.MaxPriceCents) {
			return models.Order{}, ErrOrderConstraintViolation
		}
		if product.stock < requested.Quantity {
			return models.Order{}, ErrInsufficientStock
		}
		if currency == "" {
			currency = product.currency
		} else if currency != product.currency {
			return models.Order{}, ErrMixedCurrency
		}
		if req.Currency != "" && !strings.EqualFold(req.Currency, product.currency) {
			return models.Order{}, ErrOrderConstraintViolation
		}
		quantity := int64(requested.Quantity)
		if product.priceCents > (math.MaxInt64-total)/quantity {
			return models.Order{}, errors.New("order total exceeds supported amount")
		}
		subtotal := product.priceCents * quantity
		total += subtotal
		orderItems = append(orderItems, models.OrderItem{
			ProductID: requested.ProductID, ShopID: product.shopID, ProductName: product.name,
			UnitPriceCents: product.priceCents, Quantity: requested.Quantity, SubtotalCents: subtotal,
		})
	}
	if req.MaxTotalCents != nil && total > *req.MaxTotalCents {
		return models.Order{}, ErrOrderBudgetExceeded
	}

	var order models.Order
	err = tx.QueryRow(ctx, `
INSERT INTO orders(status, currency, total_cents, idempotency_key, idempotency_request_hash)
VALUES ('pending_payment', $1, $2, $3, $4)
RETURNING id, status, trim(currency), total_cents, created_at`, currency, total, persistedIdempotencyKey, persistedRequestHash).
		Scan(&order.ID, &order.Status, &order.Currency, &order.TotalCents, &order.CreatedAt)
	if err != nil {
		return models.Order{}, err
	}

	for _, item := range orderItems {
		if _, err := tx.Exec(ctx, `UPDATE products SET stock = stock - $1 WHERE id = $2`, item.Quantity, item.ProductID); err != nil {
			return models.Order{}, err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO order_items(order_id, product_id, shop_id, product_name, unit_price_cents, quantity)
VALUES ($1, $2, $3, $4, $5, $6)`, order.ID, item.ProductID, item.ShopID, item.ProductName, item.UnitPriceCents, item.Quantity); err != nil {
			return models.Order{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return models.Order{}, err
	}

	order.Items = orderItems
	return order, nil
}

var ErrIdempotencyConflict = errors.New("idempotency key was already used with a different purchase")

func loadOrder(ctx context.Context, tx pgx.Tx, id uuid.UUID) (models.Order, error) {
	var order models.Order
	err := tx.QueryRow(ctx, `SELECT id, status, trim(currency), total_cents, payment_reference, created_at, paid_at FROM orders WHERE id = $1`, id).
		Scan(&order.ID, &order.Status, &order.Currency, &order.TotalCents, &order.PaymentReference, &order.CreatedAt, &order.PaidAt)
	if err != nil {
		return models.Order{}, err
	}
	rows, err := tx.Query(ctx, `SELECT product_id, shop_id, product_name, unit_price_cents, quantity, unit_price_cents * quantity FROM order_items WHERE order_id = $1 ORDER BY id`, id)
	if err != nil {
		return models.Order{}, err
	}
	defer rows.Close()
	order.Items = make([]models.OrderItem, 0)
	for rows.Next() {
		var item models.OrderItem
		if err := rows.Scan(&item.ProductID, &item.ShopID, &item.ProductName, &item.UnitPriceCents, &item.Quantity, &item.SubtotalCents); err != nil {
			return models.Order{}, err
		}
		order.Items = append(order.Items, item)
	}
	return order, rows.Err()
}

func (r *CatalogRepository) ConfirmOrderPayment(ctx context.Context, orderID uuid.UUID, req models.PaymentConfirmationRequest) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status, currency string
	var existingReference *uuid.UUID
	var totalCents int64
	err = tx.QueryRow(ctx, `
SELECT status, trim(currency), total_cents, payment_reference
FROM orders
WHERE id = $1
FOR UPDATE`, orderID).Scan(&status, &currency, &totalCents, &existingReference)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrOrderNotFound
	}
	if err != nil {
		return err
	}

	reference := req.PaymentReference
	paidCurrency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if req.AmountCents != totalCents || paidCurrency != currency {
		return ErrPaymentAmountMismatch
	}
	if status == "paid" {
		if existingReference != nil && *existingReference == reference {
			return nil
		}
		return ErrOrderNotPayable
	}
	if status != "pending_payment" {
		return ErrOrderNotPayable
	}

	_, err = tx.Exec(ctx, `
UPDATE orders
SET status = 'paid', payment_reference = $2, paid_at = now(), updated_at = now()
WHERE id = $1`, orderID, reference)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrPaymentReferenceConflict
		}
		return err
	}
	return tx.Commit(ctx)
}

func (r *CatalogRepository) FailOrderPayment(ctx context.Context, orderID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&status); errors.Is(err, pgx.ErrNoRows) {
		return ErrOrderNotFound
	} else if err != nil {
		return err
	}
	if status != "pending_payment" {
		return ErrOrderPaymentNotPending
	}
	if _, err := tx.Exec(ctx, `
UPDATE products p
SET stock = p.stock + oi.quantity
FROM order_items oi
WHERE oi.order_id = $1 AND oi.product_id = p.id`, orderID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET status = 'payment_failed', updated_at = now() WHERE id = $1`, orderID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *CatalogRepository) CancelOrderPayment(ctx context.Context, orderID uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&status); errors.Is(err, pgx.ErrNoRows) {
		return ErrOrderNotFound
	} else if err != nil {
		return err
	}
	if status == "cancelled" {
		return nil
	}
	if status != "pending_payment" {
		return ErrOrderNotPayable
	}
	if _, err := tx.Exec(ctx, `
UPDATE products p
SET stock = p.stock + oi.quantity
FROM order_items oi
WHERE oi.order_id = $1 AND oi.product_id = p.id`, orderID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET status = 'cancelled', updated_at = now() WHERE id = $1`, orderID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *CatalogRepository) GetOrderPaymentDetails(ctx context.Context, orderID uuid.UUID) (models.OrderPaymentDetails, error) {
	var details models.OrderPaymentDetails
	err := r.pool.QueryRow(ctx, `
SELECT id, status, total_cents, trim(currency)
FROM orders WHERE id = $1`, orderID).
		Scan(&details.ID, &details.Status, &details.TotalCents, &details.Currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.OrderPaymentDetails{}, ErrOrderNotFound
	}
	return details, err
}

func (r *CatalogRepository) GetOrder(ctx context.Context, orderID uuid.UUID) (models.Order, error) {
	var order models.Order
	err := r.pool.QueryRow(ctx, `
SELECT id, status, trim(currency), total_cents, payment_reference, created_at, paid_at
FROM orders WHERE id = $1`, orderID).
		Scan(&order.ID, &order.Status, &order.Currency, &order.TotalCents, &order.PaymentReference, &order.CreatedAt, &order.PaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Order{}, ErrOrderNotFound
	}
	if err != nil {
		return models.Order{}, err
	}
	rows, err := r.pool.Query(ctx, `
SELECT product_id, shop_id, product_name, unit_price_cents, quantity, unit_price_cents * quantity
FROM order_items WHERE order_id = $1 ORDER BY id`, orderID)
	if err != nil {
		return models.Order{}, err
	}
	defer rows.Close()
	order.Items = make([]models.OrderItem, 0)
	for rows.Next() {
		var item models.OrderItem
		if err := rows.Scan(&item.ProductID, &item.ShopID, &item.ProductName, &item.UnitPriceCents, &item.Quantity, &item.SubtotalCents); err != nil {
			return models.Order{}, err
		}
		order.Items = append(order.Items, item)
	}
	return order, rows.Err()
}
