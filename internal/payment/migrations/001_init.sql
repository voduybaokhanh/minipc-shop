CREATE TABLE payments (
  id              text PRIMARY KEY DEFAULT gen_random_uuid()::text,
  idempotency_key text NOT NULL UNIQUE,
  order_id        text NOT NULL,
  amount_cents    bigint NOT NULL CHECK (amount_cents > 0),
  status          text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now()
);
