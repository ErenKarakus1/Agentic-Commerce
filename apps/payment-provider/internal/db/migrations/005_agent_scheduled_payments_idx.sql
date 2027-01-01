CREATE INDEX IF NOT EXISTS payments_agent_schedule_idx
    ON payments(agent_id, scheduled_at DESC)
    WHERE scheduled_at IS NOT NULL;
