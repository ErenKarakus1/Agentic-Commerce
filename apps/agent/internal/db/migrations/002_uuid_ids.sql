ALTER TABLE agent_purchase_history ALTER COLUMN id DROP IDENTITY IF EXISTS;
DO $$ BEGIN
    IF (SELECT data_type FROM information_schema.columns WHERE table_name='agent_purchase_history' AND column_name='id') <> 'uuid' THEN
        ALTER TABLE agent_purchase_history ALTER COLUMN id DROP DEFAULT;
        ALTER TABLE agent_purchase_history ALTER COLUMN id TYPE UUID USING md5('agent:purchase-history:' || id::text)::uuid;
        ALTER TABLE agent_purchase_history ALTER COLUMN id SET DEFAULT gen_random_uuid();
        ALTER TABLE agent_purchase_history ALTER COLUMN agent_id TYPE UUID USING CASE WHEN agent_id::text ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN agent_id::text::uuid ELSE md5('commerce:agent:' || agent_id::text)::uuid END;
        ALTER TABLE agent_purchase_history ALTER COLUMN order_id TYPE UUID USING md5('commerce:order:' || order_id::text)::uuid;
        ALTER TABLE agent_purchase_history ALTER COLUMN payment_reference TYPE UUID USING md5('commerce:payment-reference:' || payment_reference)::uuid;
    END IF;
END $$;
