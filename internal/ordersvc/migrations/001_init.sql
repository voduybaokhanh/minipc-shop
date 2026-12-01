CREATE TABLE orders (
    id              uuid PRIMARY KEY,
    customer_id     text        NOT NULL,
    status          text        NOT NULL CHECK (status IN ('pending', 'confirmed', 'failed')),
    total_cents     bigint      NOT NULL CHECK (total_cents >= 0),
    fail_reason     text        NOT NULL DEFAULT '',
    idempotency_key text        NOT NULL UNIQUE,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE order_items (
    order_id         uuid   NOT NULL REFERENCES orders (id),
    product_id       text   NOT NULL,
    quantity         int    NOT NULL CHECK (quantity > 0),
    unit_price_cents bigint NOT NULL,
    PRIMARY KEY (order_id, product_id)
);

-- mq.OutboxSQL
CREATE TABLE IF NOT EXISTS outbox (
  id           text PRIMARY KEY,
  type         text NOT NULL,
  payload      jsonb NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz
);
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx ON outbox (created_at) WHERE published_at IS NULL;

-- mq.InboxSQL
CREATE TABLE IF NOT EXISTS processed_events (
  event_id     text PRIMARY KEY,
  processed_at timestamptz NOT NULL DEFAULT now()
);
