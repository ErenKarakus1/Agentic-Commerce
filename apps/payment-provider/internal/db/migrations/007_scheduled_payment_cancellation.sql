ALTER TABLE payments ADD COLUMN IF NOT EXISTS agent_token_id UUID;

ALTER TABLE payments DROP CONSTRAINT IF EXISTS payments_status_check;
ALTER TABLE payments ADD CONSTRAINT payments_status_check
    CHECK (status IN ('processing', 'scheduled', 'succeeded', 'canceling', 'cancelled'));
