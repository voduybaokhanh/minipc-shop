CREATE TABLE stock (
  product_id text PRIMARY KEY,
  quantity   int NOT NULL CHECK (quantity >= 0)
);

CREATE TABLE reservations (
  order_id   text NOT NULL,
  product_id text NOT NULL,
  quantity   int NOT NULL CHECK (quantity > 0),
  PRIMARY KEY (order_id, product_id)
);

-- Product IDs mp-001..mp-020 per docs/seed.md; mp-020 is the out-of-stock probe.
INSERT INTO stock (product_id, quantity)
SELECT 'mp-' || lpad(n::text, 3, '0'), CASE WHEN n = 20 THEN 5 ELSE 100000 END
FROM generate_series(1, 20) AS n;
