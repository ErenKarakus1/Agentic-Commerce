ALTER TABLE payments ALTER COLUMN id DROP IDENTITY IF EXISTS;
DO $$ BEGIN
    IF (SELECT data_type FROM information_schema.columns WHERE table_name='payments' AND column_name='id') <> 'uuid' THEN
        ALTER TABLE payments ALTER COLUMN id DROP DEFAULT;
        ALTER TABLE payments ALTER COLUMN id TYPE UUID USING md5('payment-provider:payment:' || id::text)::uuid;
        ALTER TABLE payments ALTER COLUMN id SET DEFAULT gen_random_uuid();
        ALTER TABLE payments ALTER COLUMN order_id TYPE UUID USING md5('commerce:order:' || order_id::text)::uuid;
        ALTER TABLE payments ALTER COLUMN agent_id TYPE UUID USING CASE WHEN agent_id::text ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN agent_id::text::uuid ELSE md5('commerce:agent:' || agent_id::text)::uuid END;
        ALTER TABLE payments ALTER COLUMN payment_reference TYPE UUID USING md5('commerce:payment-reference:' || payment_reference::text)::uuid;
    END IF;
END $$;
