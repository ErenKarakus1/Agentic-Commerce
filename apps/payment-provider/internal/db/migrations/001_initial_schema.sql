CREATE TABLE IF NOT EXISTS agent_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL,
    currency CHAR(3) NOT NULL DEFAULT 'USD',
    token_hash TEXT NOT NULL UNIQUE,
    max_total_cents BIGINT NOT NULL CHECK (max_total_cents > 0),
    max_payment_cents BIGINT NOT NULL CHECK (max_payment_cents > 0),
    spent_cents BIGINT NOT NULL DEFAULT 0 CHECK (spent_cents >= 0),
    issued_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS agent_tokens_agent_issued_idx
    ON agent_tokens(agent_id, issued_at DESC);

CREATE TABLE IF NOT EXISTS payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL,
    agent_id UUID NOT NULL,
    agent_token_id UUID REFERENCES agent_tokens(id),
    payment_reference UUID NOT NULL UNIQUE,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    currency CHAR(3) NOT NULL,
    status TEXT NOT NULL
        CHECK (status IN ('processing', 'scheduled', 'succeeded', 'canceling', 'cancelled')),
    scheduled_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS payments_order_id_idx ON payments(order_id);
CREATE INDEX IF NOT EXISTS payments_due_schedule_idx
    ON payments(scheduled_at)
    WHERE status = 'scheduled';
CREATE INDEX IF NOT EXISTS payments_agent_schedule_idx
    ON payments(agent_id, scheduled_at DESC)
    WHERE scheduled_at IS NOT NULL;
