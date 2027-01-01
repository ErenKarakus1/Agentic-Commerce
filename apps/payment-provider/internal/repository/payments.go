package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/ErenKarakus1/Agentic-Commerce/apps/payment-provider/internal/models"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PaymentRepository struct{ pool *pgxpool.Pool }

func NewPaymentRepository(pool *pgxpool.Pool) *PaymentRepository {
	return &PaymentRepository{pool: pool}
}

func (r *PaymentRepository) CreateAgentToken(ctx context.Context, record models.AgentTokenRecord, tokenHash string) error {
	_, err := r.pool.Exec(ctx, `
INSERT INTO agent_tokens(id, agent_id, token_hash, currency, max_total_cents, max_payment_cents, spent_cents, issued_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, 0, $7, $8)`, record.ID, record.AgentID, tokenHash, record.Currency, record.MaxTotalCents, record.MaxPaymentCents, record.IssuedAt, record.ExpiresAt)
	return err
}

var ErrAgentTokenNotFound = errors.New("agent token not found")

func (r *PaymentRepository) AgentTokenHash(ctx context.Context, id uuid.UUID) (string, error) {
	var hash string
	err := r.pool.QueryRow(ctx, `SELECT token_hash FROM agent_tokens WHERE id = $1 AND revoked_at IS NULL`, id).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrAgentTokenNotFound
	}
	return hash, err
}

func (r *PaymentRepository) MarkAgentTokenRevoked(ctx context.Context, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `UPDATE agent_tokens SET revoked_at = COALESCE(revoked_at, now()) WHERE id = $1`, id)
	return err
}

func (r *PaymentRepository) UpdateAgentTokenSpend(ctx context.Context, id uuid.UUID, spent int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE agent_tokens SET spent_cents = GREATEST(spent_cents, $2) WHERE id = $1`, id, spent)
	return err
}

func (r *PaymentRepository) ListAgentTokens(ctx context.Context) ([]models.AgentTokenSummary, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, agent_id, trim(currency), max_total_cents, max_payment_cents, spent_cents, issued_at, expires_at, revoked_at,
 CASE WHEN revoked_at IS NOT NULL THEN 'revoked' WHEN expires_at <= now() THEN 'expired' WHEN spent_cents >= max_total_cents THEN 'exhausted' ELSE 'active' END
FROM agent_tokens ORDER BY issued_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tokens := make([]models.AgentTokenSummary, 0)
	for rows.Next() {
		var token models.AgentTokenSummary
		if err := rows.Scan(&token.ID, &token.AgentID, &token.Currency, &token.MaxTotalCents, &token.MaxPaymentCents, &token.SpentCents, &token.IssuedAt, &token.ExpiresAt, &token.RevokedAt, &token.Status); err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
	}
	return tokens, rows.Err()
}

func (r *PaymentRepository) CreateProcessingPayment(ctx context.Context, req models.CreatePaymentRequest, agentID, reference uuid.UUID) (models.Payment, error) {
	var payment models.Payment
	err := r.pool.QueryRow(ctx, `
INSERT INTO payments(order_id, agent_id, payment_reference, amount_cents, currency, status)
VALUES ($1, $2, $3, $4, upper($5), 'processing')
RETURNING id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at`,
		req.OrderID, agentID, reference, req.AmountCents, strings.TrimSpace(req.Currency)).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt)
	return payment, err
}

func (r *PaymentRepository) CreateScheduledPayment(ctx context.Context, req models.CreateScheduledPaymentRequest, agentID, reference uuid.UUID) (models.Payment, error) {
	var payment models.Payment
	err := r.pool.QueryRow(ctx, `
INSERT INTO payments(order_id, agent_id, payment_reference, amount_cents, currency, status, scheduled_at)
VALUES ($1, $2, $3, $4, upper($5), 'scheduled', $6)
RETURNING id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at, scheduled_at`,
		req.OrderID, agentID, reference, req.AmountCents, strings.TrimSpace(req.Currency), req.ScheduledAt).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.ScheduledAt)
	return payment, err
}

func (r *PaymentRepository) ListDueScheduled(ctx context.Context, limit int) ([]models.Payment, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at, scheduled_at
FROM payments
WHERE status = 'scheduled' AND scheduled_at <= now()
ORDER BY scheduled_at, id
LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	payments := make([]models.Payment, 0)
	for rows.Next() {
		var payment models.Payment
		if err := rows.Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.ScheduledAt); err != nil {
			return nil, err
		}
		payments = append(payments, payment)
	}
	return payments, rows.Err()
}

func (r *PaymentRepository) MarkPaymentSucceeded(ctx context.Context, paymentID uuid.UUID) (models.Payment, error) {
	var payment models.Payment
	err := r.pool.QueryRow(ctx, `
UPDATE payments SET status = 'succeeded', updated_at = now()
WHERE id = $1 AND status IN ('processing', 'scheduled')
RETURNING id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at`, paymentID).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt)
	return payment, err
}

func (r *PaymentRepository) GetPayment(ctx context.Context, paymentID uuid.UUID) (models.Payment, error) {
	var payment models.Payment
	err := r.pool.QueryRow(ctx, `
SELECT id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at, scheduled_at
FROM payments WHERE id = $1`, paymentID).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.ScheduledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Payment{}, ErrPaymentNotFound
	}
	return payment, err
}

func (r *PaymentRepository) ListScheduledPayments(ctx context.Context, agentID uuid.UUID, limit int) ([]models.Payment, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at, scheduled_at
FROM payments WHERE agent_id = $1 AND scheduled_at IS NOT NULL
ORDER BY scheduled_at DESC, id DESC LIMIT $2`, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	payments := make([]models.Payment, 0)
	for rows.Next() {
		var payment models.Payment
		if err := rows.Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.ScheduledAt); err != nil {
			return nil, err
		}
		payments = append(payments, payment)
	}
	return payments, rows.Err()
}

var ErrPaymentNotFound = errors.New("payment not found")
