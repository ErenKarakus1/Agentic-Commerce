ALTER TABLE products DROP CONSTRAINT IF EXISTS products_shop_id_fkey;
ALTER TABLE order_items DROP CONSTRAINT IF EXISTS order_items_order_id_fkey;
ALTER TABLE order_items DROP CONSTRAINT IF EXISTS order_items_product_id_fkey;
ALTER TABLE order_items DROP CONSTRAINT IF EXISTS order_items_shop_id_fkey;

ALTER TABLE shops ALTER COLUMN id DROP IDENTITY IF EXISTS;
ALTER TABLE products ALTER COLUMN id DROP IDENTITY IF EXISTS;
ALTER TABLE orders ALTER COLUMN id DROP IDENTITY IF EXISTS;
ALTER TABLE order_items ALTER COLUMN id DROP IDENTITY IF EXISTS;

DO $$ BEGIN
    IF (SELECT data_type FROM information_schema.columns WHERE table_name='shops' AND column_name='id') <> 'uuid' THEN
        ALTER TABLE shops ALTER COLUMN id DROP DEFAULT;
        ALTER TABLE shops ALTER COLUMN id TYPE UUID USING md5('commerce:shop:' || id::text)::uuid;
        ALTER TABLE shops ALTER COLUMN id SET DEFAULT gen_random_uuid();
    END IF;
    IF (SELECT data_type FROM information_schema.columns WHERE table_name='products' AND column_name='id') <> 'uuid' THEN
        ALTER TABLE products ALTER COLUMN id DROP DEFAULT;
        ALTER TABLE products ALTER COLUMN id TYPE UUID USING md5('commerce:product:' || id::text)::uuid;
        ALTER TABLE products ALTER COLUMN id SET DEFAULT gen_random_uuid();
        ALTER TABLE products ALTER COLUMN shop_id TYPE UUID USING md5('commerce:shop:' || shop_id::text)::uuid;
    END IF;
    IF (SELECT data_type FROM information_schema.columns WHERE table_name='orders' AND column_name='id') <> 'uuid' THEN
        ALTER TABLE orders ALTER COLUMN id DROP DEFAULT;
        ALTER TABLE orders ALTER COLUMN id TYPE UUID USING md5('commerce:order:' || id::text)::uuid;
        ALTER TABLE orders ALTER COLUMN id SET DEFAULT gen_random_uuid();
    END IF;
    IF (SELECT data_type FROM information_schema.columns WHERE table_name='order_items' AND column_name='id') <> 'uuid' THEN
        ALTER TABLE order_items ALTER COLUMN id DROP DEFAULT;
        ALTER TABLE order_items ALTER COLUMN id TYPE UUID USING md5('commerce:order-item:' || id::text)::uuid;
        ALTER TABLE order_items ALTER COLUMN id SET DEFAULT gen_random_uuid();
        ALTER TABLE order_items ALTER COLUMN order_id TYPE UUID USING md5('commerce:order:' || order_id::text)::uuid;
        ALTER TABLE order_items ALTER COLUMN product_id TYPE UUID USING md5('commerce:product:' || product_id::text)::uuid;
        ALTER TABLE order_items ALTER COLUMN shop_id TYPE UUID USING md5('commerce:shop:' || shop_id::text)::uuid;
    END IF;
    IF (SELECT data_type FROM information_schema.columns WHERE table_name='orders' AND column_name='payment_reference') = 'text' THEN
        ALTER TABLE orders ALTER COLUMN payment_reference TYPE UUID USING md5('commerce:payment-reference:' || payment_reference)::uuid;
    END IF;
END $$;

ALTER TABLE products ADD CONSTRAINT products_shop_id_fkey FOREIGN KEY (shop_id) REFERENCES shops(id) ON DELETE CASCADE;
ALTER TABLE order_items ADD CONSTRAINT order_items_order_id_fkey FOREIGN KEY (order_id) REFERENCES orders(id) ON DELETE CASCADE;
ALTER TABLE order_items ADD CONSTRAINT order_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES products(id) ON DELETE RESTRICT;
ALTER TABLE order_items ADD CONSTRAINT order_items_shop_id_fkey FOREIGN KEY (shop_id) REFERENCES shops(id) ON DELETE RESTRICT;
