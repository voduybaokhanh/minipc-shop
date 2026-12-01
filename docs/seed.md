# Seed data contract

Catalog and inventory cannot read each other's schema, so both seed from this shared contract.

- 20 products, IDs `mp-001` … `mp-020` (text), SKUs `MINIPC-001` … `MINIPC-020`.
- Inventory stock: every product starts at 100000 units (load tests must not run dry) except
  `mp-020`, which starts at 5 (used to test out-of-stock → 409).
- Prices in cents (USD), range 12900–149900. Specs keys: `cpu`, `ram`, `storage`, `gpu`, `os`.
