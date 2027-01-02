package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PurchaseHistoryRepository struct{ pool *pgxpool.Pool }

func NewPurchaseHistoryRepository(pool *pgxpool.Pool) *PurchaseHistoryRepository {
	return &PurchaseHistoryRepository{pool: pool}
}

func (r *PurchaseHistoryRepository) SeedDemoIfEmpty(ctx context.Context, agentID uuid.UUID) (bool, error) {
	if agentID == uuid.Nil {
		return false, fmt.Errorf("seed demo history: agent id is required")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, agentID.String()); err != nil {
		return false, fmt.Errorf("lock demo history seed: %w", err)
	}
	var hasHistory bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agent_purchase_history WHERE agent_id = $1)`, agentID).Scan(&hasHistory); err != nil {
		return false, fmt.Errorf("check existing purchase history: %w", err)
	}
	if hasHistory {
		return false, tx.Commit(ctx)
	}

	now := time.Now().UTC()
	for _, purchase := range demoPurchases(agentID, now) {
		items, err := json.Marshal(purchase.Items)
		if err != nil {
			return false, fmt.Errorf("encode sample purchase: %w", err)
		}
		var total int64
		for _, item := range purchase.Items {
			total += item.SubtotalCents
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO agent_purchase_history(agent_id, order_id, payment_reference, total_cents, currency, items, purchased_at, is_demo)
VALUES ($1, $2, $3, $4, 'USD', $5::jsonb, $6, TRUE)
ON CONFLICT (agent_id, order_id) DO NOTHING`,
			agentID, purchase.OrderID, purchase.PaymentReference, total, items, purchase.PurchasedAt); err != nil {
			return false, fmt.Errorf("insert sample purchase history: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit sample purchase history: %w", err)
	}
	return true, nil
}

type demoPurchase struct {
	OrderID          uuid.UUID
	PaymentReference uuid.UUID
	PurchasedAt      time.Time
	Items            []models.OrderItem
}

func demoPurchases(agentID uuid.UUID, now time.Time) []demoPurchase {
	type itemSeed struct {
		name       string
		priceCents int64
	}
	type purchaseSeed struct {
		key  string
		age  time.Duration
		item itemSeed
	}
	seeds := []purchaseSeed{
		{key: "pan-1", age: 3 * 24 * time.Hour, item: itemSeed{name: "12-Inch Carbon Steel Frying Pan", priceCents: 4200}},
		{key: "grinder-1", age: 4 * 24 * time.Hour, item: itemSeed{name: "Northside Compact Coffee Grinder", priceCents: 4800}},
		{key: "pan-2", age: 6 * 24 * time.Hour, item: itemSeed{name: "12-Inch Carbon Steel Frying Pan", priceCents: 4200}},
		{key: "pan-3", age: 9 * 24 * time.Hour, item: itemSeed{name: "Stainless Steel Everyday Frying Pan", priceCents: 3800}},
		{key: "grinder-2", age: 11 * 24 * time.Hour, item: itemSeed{name: "Northside Compact Coffee Grinder", priceCents: 4800}},
		{key: "pan-4", age: 14 * 24 * time.Hour, item: itemSeed{name: "Stainless Steel Everyday Frying Pan", priceCents: 3800}},
		{key: "grinder-3", age: 18 * 24 * time.Hour, item: itemSeed{name: "Northside Compact Coffee Grinder", priceCents: 4800}},
		{key: "pan-5", age: 21 * 24 * time.Hour, item: itemSeed{name: "12-Inch Carbon Steel Frying Pan", priceCents: 4200}},
	}
	purchases := make([]demoPurchase, 0, len(seeds))
	for _, seed := range seeds {
		item := models.OrderItem{
			ProductName: seed.item.name, UnitPriceCents: seed.item.priceCents,
			Quantity: 1, SubtotalCents: seed.item.priceCents,
		}
		purchases = append(purchases, demoPurchase{
			OrderID:          uuid.NewSHA1(uuid.NameSpaceURL, []byte("agentic-commerce-demo-order:"+agentID.String()+":"+seed.key)),
			PaymentReference: uuid.NewSHA1(uuid.NameSpaceURL, []byte("agentic-commerce-demo-payment:"+agentID.String()+":"+seed.key)),
			PurchasedAt:      now.Add(-seed.age),
			Items:            []models.OrderItem{item},
		})
	}
	return purchases
}

func (r *PurchaseHistoryRepository) Record(ctx context.Context, agentID uuid.UUID, purchase models.PurchaseResponse) error {
	items, err := json.Marshal(purchase.Order.Items)
	if err != nil {
		return err
	}
	_, err = r.pool.Exec(ctx, `
INSERT INTO agent_purchase_history(agent_id, order_id, payment_reference, total_cents, currency, items)
VALUES ($1, $2, $3, $4, upper($5), $6::jsonb)
ON CONFLICT (agent_id, order_id) DO UPDATE
SET payment_reference = EXCLUDED.payment_reference,
    total_cents = EXCLUDED.total_cents,
    currency = EXCLUDED.currency,
    items = EXCLUDED.items`,
		agentID, purchase.Order.ID, purchase.Payment.PaymentReference,
		purchase.Order.TotalCents, purchase.Order.Currency, items)
	return err
}

func (r *PurchaseHistoryRepository) List(ctx context.Context, agentID uuid.UUID, limit int) ([]models.PurchaseHistoryEntry, error) {
	rows, err := r.pool.Query(ctx, `
SELECT order_id, payment_reference, total_cents, trim(currency), items, purchased_at, is_demo
FROM agent_purchase_history
WHERE agent_id = $1
ORDER BY purchased_at DESC, id DESC
LIMIT $2`, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	history := make([]models.PurchaseHistoryEntry, 0)
	for rows.Next() {
		var entry models.PurchaseHistoryEntry
		var items []byte
		if err := rows.Scan(&entry.OrderID, &entry.PaymentReference, &entry.TotalCents, &entry.Currency, &items, &entry.PurchasedAt, &entry.IsDemo); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(items, &entry.Items); err != nil {
			return nil, err
		}
		history = append(history, entry)
	}
	return history, rows.Err()
}
