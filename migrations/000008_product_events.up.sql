CREATE TABLE IF NOT EXISTS product_events
(
    ts      TIMESTAMPTZ NOT NULL DEFAULT now(),
    event   TEXT        NOT NULL,
    user_id TEXT        NOT NULL,
    props   JSONB       NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS idx_product_events_user_ts ON product_events (user_id, ts DESC);
CREATE INDEX IF NOT EXISTS idx_product_events_event_ts ON product_events (event, ts DESC);
