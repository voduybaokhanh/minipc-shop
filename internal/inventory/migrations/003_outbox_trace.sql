-- Carries the W3C traceparent of the producing span; NULL for rows written before tracing.
ALTER TABLE outbox ADD COLUMN IF NOT EXISTS traceparent text;
