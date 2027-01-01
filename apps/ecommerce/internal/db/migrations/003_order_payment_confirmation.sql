ALTER TABLE orders
    ADD COLUMN IF NOT EXISTS payment_reference TEXT,
    ADD COLUMN IF NOT EXISTS paid_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS orders_payment_reference_idx
    ON orders(payment_reference)
    WHERE payment_reference IS NOT NULL;
