CREATE TABLE IF NOT EXISTS agent_purchase_history (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    agent_id TEXT NOT NULL,
    order_id BIGINT NOT NULL,
    payment_reference TEXT NOT NULL,
    total_cents BIGINT NOT NULL CHECK (total_cents > 0),
    currency CHAR(3) NOT NULL,
    items JSONB NOT NULL,
    purchased_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (agent_id, order_id)
);

CREATE INDEX IF NOT EXISTS agent_purchase_history_agent_purchased_idx
    ON agent_purchase_history(agent_id, purchased_at DESC);
