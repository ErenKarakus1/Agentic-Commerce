ALTER TABLE products ADD COLUMN IF NOT EXISTS active BOOLEAN NOT NULL DEFAULT TRUE;

CREATE INDEX IF NOT EXISTS products_active_shop_name_idx
    ON products(shop_id, name)
    WHERE active;
