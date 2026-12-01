-- Compensation for orders failed after (or before) their charge: refunded_at marks a refunded charge;
-- payment_cancels is a tombstone so a charge arriving after OrderFailed is refused.
ALTER TABLE payments ADD COLUMN IF NOT EXISTS refunded_at timestamptz;
CREATE TABLE IF NOT EXISTS payment_cancels (
  order_id   text PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT now()
);
