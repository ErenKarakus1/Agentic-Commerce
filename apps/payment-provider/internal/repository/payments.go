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
	err := r.pool.QueryRow(ctx, `SELECT token_hash FROM agent_tokens WHERE id = $1`, id).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrAgentTokenNotFound
	}
	return hash, err
}

func (r *PaymentRepository) AgentTokenUsable(ctx context.Context, id uuid.UUID) (bool, error) {
	var usable bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agent_tokens WHERE id = $1 AND revoked_at IS NULL AND expires_at > now())`, id).Scan(&usable)
	return usable, err
}

func (r *PaymentRepository) AgentTokenNotRevoked(ctx context.Context, id uuid.UUID) (bool, error) {
	var notRevoked bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agent_tokens WHERE id = $1 AND revoked_at IS NULL)`, id).Scan(&notRevoked)
	return notRevoked, err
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

func (r *PaymentRepository) CreateProcessingPayment(ctx context.Context, req models.CreatePaymentRequest, agentID, reference, idempotencyKey uuid.UUID, requestHash string) (models.Payment, error) {
	var payment models.Payment
	err := r.pool.QueryRow(ctx, `
	INSERT INTO payments(order_id, agent_id, payment_reference, amount_cents, currency, status, idempotency_key, idempotency_request_hash)
	VALUES ($1, $2, $3, $4, upper($5), 'processing', $6, $7)
	ON CONFLICT (idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING
	RETURNING id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at`,
		req.OrderID, agentID, reference, req.AmountCents, strings.TrimSpace(req.Currency), idempotencyKey, requestHash).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = r.pool.QueryRow(ctx, `SELECT id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at, idempotency_request_hash FROM payments WHERE idempotency_key = $1`, idempotencyKey).
			Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.IdempotencyRequestHash)
		if err == nil && payment.IdempotencyRequestHash != requestHash {
			return models.Payment{}, ErrIdempotencyConflict
		}
	}
	return payment, err
}

var ErrIdempotencyConflict = errors.New("idempotency key was reused with different payment details")

func (r *PaymentRepository) GetPaymentByIdempotencyKey(ctx context.Context, key uuid.UUID) (models.Payment, string, error) {
	var payment models.Payment
	var requestHash string
	err := r.pool.QueryRow(ctx, `SELECT id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at, idempotency_request_hash FROM payments WHERE idempotency_key = $1`, key).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &requestHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Payment{}, "", ErrPaymentNotFound
	}
	return payment, requestHash, err
}

func (r *PaymentRepository) CreateScheduledPayment(ctx context.Context, req models.CreateScheduledPaymentRequest, agentID, agentTokenID, reference uuid.UUID) (models.Payment, error) {
	var payment models.Payment
	err := r.pool.QueryRow(ctx, `
	INSERT INTO payments(order_id, agent_id, agent_token_id, payment_reference, amount_cents, currency, status, scheduled_at)
	VALUES ($1, $2, $3, $4, $5, upper($6), 'scheduled', $7)
	RETURNING id, order_id, agent_id, agent_token_id, payment_reference, amount_cents, trim(currency), status, created_at, scheduled_at`,
		req.OrderID, agentID, agentTokenID, reference, req.AmountCents, strings.TrimSpace(req.Currency), req.ScheduledAt).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.AgentTokenID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.ScheduledAt)
	return payment, err
}

func (r *PaymentRepository) ClaimDueScheduled(ctx context.Context, limit int) ([]models.Payment, error) {
	rows, err := r.pool.Query(ctx, `
	WITH due AS (
		SELECT id FROM payments
		WHERE status = 'scheduled' AND scheduled_at <= now()
		ORDER BY scheduled_at, id
		LIMIT $1
		FOR UPDATE SKIP LOCKED
	)
	UPDATE payments p SET status = 'processing', updated_at = now()
	FROM due WHERE p.id = due.id
	RETURNING p.id, p.order_id, p.agent_id, p.agent_token_id, p.payment_reference, p.amount_cents,
		trim(p.currency), p.status, p.created_at, p.scheduled_at`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	payments := make([]models.Payment, 0)
	for rows.Next() {
		var payment models.Payment
		if err := rows.Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.AgentTokenID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.ScheduledAt); err != nil {
			return nil, err
		}
		payments = append(payments, payment)
	}
	return payments, rows.Err()
}

func (r *PaymentRepository) ReschedulePayment(ctx context.Context, paymentID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
UPDATE payments SET status = 'scheduled', updated_at = now()
WHERE id = $1 AND status = 'processing' AND scheduled_at IS NOT NULL`, paymentID)
	return err
}

func (r *PaymentRepository) RecoverStaleScheduled(ctx context.Context) error {
	_, err := r.pool.Exec(ctx, `
UPDATE payments SET status = 'scheduled', updated_at = now()
WHERE status = 'processing' AND scheduled_at IS NOT NULL AND updated_at < now() - interval '1 minute'`)
	return err
}

var ErrScheduleNotCancellable = errors.New("scheduled payment can no longer be cancelled")

func (r *PaymentRepository) BeginCancelScheduledPayment(ctx context.Context, paymentID, agentID uuid.UUID) (models.Payment, error) {
	var payment models.Payment
	err := r.pool.QueryRow(ctx, `
UPDATE payments SET status = 'canceling', updated_at = now()
WHERE id = $1 AND agent_id = $2 AND status = 'scheduled' AND scheduled_at > now()
RETURNING id, order_id, agent_id, agent_token_id, payment_reference, amount_cents, trim(currency), status, created_at, scheduled_at`, paymentID, agentID).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.AgentTokenID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.ScheduledAt)
	if err == nil {
		return payment, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return models.Payment{}, err
	}
	err = r.pool.QueryRow(ctx, `
SELECT id, order_id, agent_id, agent_token_id, payment_reference, amount_cents, trim(currency), status, created_at, scheduled_at
FROM payments WHERE id = $1 AND agent_id = $2 AND scheduled_at IS NOT NULL`, paymentID, agentID).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.AgentTokenID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.ScheduledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Payment{}, ErrPaymentNotFound
	}
	if err != nil {
		return models.Payment{}, err
	}
	if payment.Status == "canceling" || payment.Status == "cancelled" {
		return payment, nil
	}
	return models.Payment{}, ErrScheduleNotCancellable
}

func (r *PaymentRepository) BeginCancelClaimedScheduledPayment(ctx context.Context, paymentID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
UPDATE payments SET status = 'canceling', updated_at = now()
WHERE id = $1 AND status = 'processing' AND scheduled_at IS NOT NULL`, paymentID)
	return err
}

func (r *PaymentRepository) ListFutureScheduledPaymentsByToken(ctx context.Context, tokenID uuid.UUID) ([]models.Payment, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, order_id, agent_id, agent_token_id, payment_reference, amount_cents, trim(currency), status, created_at, scheduled_at
FROM payments
WHERE agent_token_id = $1 AND ((status = 'scheduled' AND scheduled_at > now()) OR status = 'canceling')
ORDER BY scheduled_at, id`, tokenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	payments := make([]models.Payment, 0)
	for rows.Next() {
		var payment models.Payment
		if err := rows.Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.AgentTokenID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.ScheduledAt); err != nil {
			return nil, err
		}
		payments = append(payments, payment)
	}
	return payments, rows.Err()
}

func (r *PaymentRepository) FinalizeCancelScheduledPayment(ctx context.Context, paymentID uuid.UUID) (models.Payment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return models.Payment{}, err
	}
	defer tx.Rollback(ctx)

	var payment models.Payment
	err = tx.QueryRow(ctx, `
UPDATE payments SET status = 'cancelled', updated_at = now()
WHERE id = $1 AND status = 'canceling'
RETURNING id, order_id, agent_id, agent_token_id, payment_reference, amount_cents, trim(currency), status, created_at, scheduled_at`, paymentID).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.AgentTokenID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt, &payment.ScheduledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Payment{}, ErrScheduleNotCancellable
	}
	if err != nil {
		return models.Payment{}, err
	}
	if payment.AgentTokenID != uuid.Nil {
		if _, err := tx.Exec(ctx, `UPDATE agent_tokens SET spent_cents = GREATEST(0, spent_cents - $2) WHERE id = $1`, payment.AgentTokenID, payment.AmountCents); err != nil {
			return models.Payment{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return models.Payment{}, err
	}
	return payment, nil
}

func (r *PaymentRepository) MarkPaymentSucceeded(ctx context.Context, paymentID uuid.UUID) (models.Payment, error) {
	var payment models.Payment
	err := r.pool.QueryRow(ctx, `
UPDATE payments SET status = 'succeeded', updated_at = now()
WHERE id = $1 AND status IN ('processing', 'scheduled')
RETURNING id, order_id, agent_id, payment_reference, amount_cents, trim(currency), status, created_at`, paymentID).
		Scan(&payment.ID, &payment.OrderID, &payment.AgentID, &payment.PaymentReference, &payment.AmountCents, &payment.Currency, &payment.Status, &payment.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r.GetPayment(ctx, paymentID)
	}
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
ORDER BY
    CASE WHEN status IN ('scheduled', 'canceling') THEN 0 ELSE 1 END,
    CASE WHEN status IN ('scheduled', 'canceling') THEN scheduled_at END ASC NULLS LAST,
    scheduled_at DESC,
    id DESC
LIMIT $2`, agentID, limit)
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
