ALTER TABLE payments
    ADD COLUMN IF NOT EXISTS scheduled_at TIMESTAMPTZ;

ALTER TABLE payments DROP CONSTRAINT IF EXISTS payments_status_check;
ALTER TABLE payments ADD CONSTRAINT payments_status_check
    CHECK (status IN ('processing', 'scheduled', 'succeeded', 'canceling', 'cancelled'));

CREATE INDEX IF NOT EXISTS payments_due_schedule_idx
    ON payments(scheduled_at)
    WHERE status = 'scheduled';
