package repository

import (
	"context"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PaymentRepository struct{ pool *pgxpool.Pool }

func NewPaymentRepository(pool *pgxpool.Pool) *PaymentRepository {
	return &PaymentRepository{pool: pool}
}

func (r *PaymentRepository) CreateProcessingPayment(ctx context.Context, req models.CreatePaymentRequest, agentID, reference string) (models.Payment, error) {
	var payment models.Payment
	err := r.pool.QueryRow(ctx, `
INSERT INTO payments(order_id, agent_id, payment_reference, amount_cents, currency, status)
VALUES ($1, $2, $3, $4, upper($5), 'processing')
RETURNING id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at`,
		req.OrderID, agentID, reference, req.AmountCents, strings.TrimSpace(req.Currency)).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt)
	return payment, err
}

func (r *PaymentRepository) MarkPaymentSucceeded(ctx context.Context, paymentID int64) (models.Payment, error) {
	var payment models.Payment
	err := r.pool.QueryRow(ctx, `
UPDATE payments SET status = 'succeeded', updated_at = now()
WHERE id = $1 AND status = 'processing'
RETURNING id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at`, paymentID).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt)
	return payment, err
}
