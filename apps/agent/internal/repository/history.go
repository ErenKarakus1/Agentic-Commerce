package repository

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/agent/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PurchaseHistoryRepository struct{ pool *pgxpool.Pool }

func NewPurchaseHistoryRepository(pool *pgxpool.Pool) *PurchaseHistoryRepository {
	return &PurchaseHistoryRepository{pool: pool}
}

func (r *PurchaseHistoryRepository) Record(ctx context.Context, agentID string, purchase models.PurchaseResponse) error {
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
		strings.TrimSpace(agentID), purchase.Order.ID, purchase.Payment.PaymentReference,
		purchase.Order.TotalCents, purchase.Order.Currency, items)
	return err
}

func (r *PurchaseHistoryRepository) List(ctx context.Context, agentID string, limit int) ([]models.PurchaseHistoryEntry, error) {
	rows, err := r.pool.Query(ctx, `
SELECT order_id, payment_reference, total_cents, trim(currency), items, purchased_at
FROM agent_purchase_history
WHERE agent_id = $1
ORDER BY purchased_at DESC, id DESC
LIMIT $2`, strings.TrimSpace(agentID), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	history := make([]models.PurchaseHistoryEntry, 0)
	for rows.Next() {
		var entry models.PurchaseHistoryEntry
		var items []byte
		if err := rows.Scan(&entry.OrderID, &entry.PaymentReference, &entry.TotalCents, &entry.Currency, &items, &entry.PurchasedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(items, &entry.Items); err != nil {
			return nil, err
		}
		history = append(history, entry)
	}
	return history, rows.Err()
}
