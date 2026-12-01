CREATE TABLE products (
  id          text PRIMARY KEY,
  sku         text NOT NULL UNIQUE,
  name        text NOT NULL,
  price_cents bigint NOT NULL CHECK (price_cents >= 0),
  specs       jsonb NOT NULL DEFAULT '{}'
);

-- IDs/SKUs follow docs/seed.md (inventory seeds the same IDs).
INSERT INTO products (id, sku, name, price_cents, specs) VALUES
  ('mp-001','MINIPC-001','Mini PC Intel N100 4GB',12900,'{"cpu":"Intel N100","ram":"4GB","storage":"128GB SSD","gpu":"Intel UHD Graphics","os":"Windows 11 Pro"}'),
  ('mp-002','MINIPC-002','Mini PC Intel N100 8GB',20111,'{"cpu":"Intel N100","ram":"8GB","storage":"128GB SSD","gpu":"Intel UHD Graphics","os":"Ubuntu 24.04"}'),
  ('mp-003','MINIPC-003','Mini PC Intel N150 8GB',27321,'{"cpu":"Intel N150","ram":"8GB","storage":"256GB SSD","gpu":"Intel UHD Graphics","os":"Windows 11 Pro"}'),
  ('mp-004','MINIPC-004','Mini PC Intel i3-N305 8GB',34532,'{"cpu":"Intel i3-N305","ram":"8GB","storage":"256GB SSD","gpu":"Intel UHD Graphics","os":"Ubuntu 24.04"}'),
  ('mp-005','MINIPC-005','Mini PC Intel i3-1215U 8GB',41742,'{"cpu":"Intel i3-1215U","ram":"8GB","storage":"256GB SSD","gpu":"Intel UHD Graphics","os":"Windows 11 Pro"}'),
  ('mp-006','MINIPC-006','Mini PC Intel i5-1235U 16GB',48953,'{"cpu":"Intel i5-1235U","ram":"16GB","storage":"512GB SSD","gpu":"Intel UHD Graphics","os":"Ubuntu 24.04"}'),
  ('mp-007','MINIPC-007','Mini PC Intel i5-12450H 16GB',56163,'{"cpu":"Intel i5-12450H","ram":"16GB","storage":"512GB SSD","gpu":"Intel UHD Graphics","os":"Windows 11 Pro"}'),
  ('mp-008','MINIPC-008','Mini PC Intel i5-13420H 16GB',63374,'{"cpu":"Intel i5-13420H","ram":"16GB","storage":"512GB SSD","gpu":"Intel UHD Graphics","os":"Ubuntu 24.04"}'),
  ('mp-009','MINIPC-009','Mini PC Intel i7-1255U 16GB',70584,'{"cpu":"Intel i7-1255U","ram":"16GB","storage":"512GB SSD","gpu":"Intel UHD Graphics","os":"Windows 11 Pro"}'),
  ('mp-010','MINIPC-010','Mini PC Intel i7-13620H 16GB',77795,'{"cpu":"Intel i7-13620H","ram":"16GB","storage":"512GB SSD","gpu":"Intel UHD Graphics","os":"Ubuntu 24.04"}'),
  ('mp-011','MINIPC-011','Mini PC AMD Ryzen 5 5560U 16GB',85005,'{"cpu":"AMD Ryzen 5 5560U","ram":"16GB","storage":"512GB SSD","gpu":"AMD Radeon Graphics","os":"Windows 11 Pro"}'),
  ('mp-012','MINIPC-012','Mini PC AMD Ryzen 5 5600H 16GB',92216,'{"cpu":"AMD Ryzen 5 5600H","ram":"16GB","storage":"1024GB SSD","gpu":"AMD Radeon Graphics","os":"Ubuntu 24.04"}'),
  ('mp-013','MINIPC-013','Mini PC AMD Ryzen 5 7640HS 32GB',99426,'{"cpu":"AMD Ryzen 5 7640HS","ram":"32GB","storage":"1024GB SSD","gpu":"AMD Radeon Graphics","os":"Windows 11 Pro"}'),
  ('mp-014','MINIPC-014','Mini PC AMD Ryzen 7 5800H 32GB',106637,'{"cpu":"AMD Ryzen 7 5800H","ram":"32GB","storage":"1024GB SSD","gpu":"AMD Radeon Graphics","os":"Ubuntu 24.04"}'),
  ('mp-015','MINIPC-015','Mini PC AMD Ryzen 7 6800H 32GB',113847,'{"cpu":"AMD Ryzen 7 6800H","ram":"32GB","storage":"1024GB SSD","gpu":"AMD Radeon Graphics","os":"Windows 11 Pro"}'),
  ('mp-016','MINIPC-016','Mini PC AMD Ryzen 7 7735HS 32GB',121058,'{"cpu":"AMD Ryzen 7 7735HS","ram":"32GB","storage":"1024GB SSD","gpu":"AMD Radeon Graphics","os":"Ubuntu 24.04"}'),
  ('mp-017','MINIPC-017','Mini PC AMD Ryzen 7 7840HS 32GB',128268,'{"cpu":"AMD Ryzen 7 7840HS","ram":"32GB","storage":"1024GB SSD","gpu":"AMD Radeon Graphics","os":"Windows 11 Pro"}'),
  ('mp-018','MINIPC-018','Mini PC AMD Ryzen 9 6900HX 64GB',135479,'{"cpu":"AMD Ryzen 9 6900HX","ram":"64GB","storage":"2048GB SSD","gpu":"AMD Radeon Graphics","os":"Ubuntu 24.04"}'),
  ('mp-019','MINIPC-019','Mini PC AMD Ryzen 9 7940HS 64GB',142689,'{"cpu":"AMD Ryzen 9 7940HS","ram":"64GB","storage":"2048GB SSD","gpu":"AMD Radeon Graphics","os":"Windows 11 Pro"}'),
  ('mp-020','MINIPC-020','Mini PC AMD Ryzen 9 8945HS 64GB',149900,'{"cpu":"AMD Ryzen 9 8945HS","ram":"64GB","storage":"2048GB SSD","gpu":"AMD Radeon Graphics","os":"Ubuntu 24.04"}');
