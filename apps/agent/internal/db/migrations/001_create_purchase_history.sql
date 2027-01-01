CREATE TABLE IF NOT EXISTS agent_purchase_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL,
    order_id UUID NOT NULL,
    payment_reference UUID NOT NULL,
    total_cents BIGINT NOT NULL CHECK (total_cents > 0),
    currency CHAR(3) NOT NULL,
    items JSONB NOT NULL,
    purchased_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (agent_id, order_id)
);

CREATE INDEX IF NOT EXISTS agent_purchase_history_agent_purchased_idx
    ON agent_purchase_history(agent_id, purchased_at DESC);
