CREATE TABLE IF NOT EXISTS agent_tokens (
    id UUID PRIMARY KEY,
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

CREATE INDEX IF NOT EXISTS agent_tokens_agent_issued_idx ON agent_tokens(agent_id, issued_at DESC);
