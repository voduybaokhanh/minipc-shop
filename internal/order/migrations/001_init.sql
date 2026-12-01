CREATE TABLE orders (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id     text        NOT NULL,
    status          text        NOT NULL CHECK (status IN ('confirmed', 'failed')),
    total_cents     bigint      NOT NULL CHECK (total_cents >= 0),
    fail_reason     text        NOT NULL DEFAULT '',
    idempotency_key text        NOT NULL UNIQUE,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE order_items (
    order_id         uuid   NOT NULL REFERENCES orders (id),
    product_id       text   NOT NULL,
    quantity         int    NOT NULL CHECK (quantity > 0),
    unit_price_cents bigint NOT NULL,
    PRIMARY KEY (order_id, product_id)
);
