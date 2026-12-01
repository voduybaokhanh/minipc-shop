# minipc-shop

Mini PC e-commerce backend. Phase 1 is a Go modular monolith; later phases split it into microservices and compare load-test numbers.

## Luồng đặt hàng (Phase 1)

```mermaid
flowchart TD
  A[Khách gửi đơn hàng] --> B{Dữ liệu hợp lệ?}
  B -- Không --> X[400 invalid_input]
  B -- Có --> C{Đã có đơn cùng idempotencyKey?}
  C -- Có --> R[Trả lại đơn cũ]
  C -- Không --> D[Lấy giá từ catalog]
  D --> E{Giữ được tồn kho?}
  E -- Không --> Y[409 out_of_stock]
  E -- Có --> F{Thanh toán thành công?}
  F -- Không --> G[Trả tồn kho, lưu đơn failed, 402]
  F -- Có --> H[Lưu đơn confirmed]
  H --> I[Ghi thông báo]
```

Thông báo là best-effort: lỗi ghi thông báo chỉ được log, không làm hỏng đơn. Phần giữ kho, thanh toán và trả kho là mầm của Saga ở Phase 2.

## Ranh giới module

```mermaid
flowchart LR
  subgraph App[Monolith Go]
    order --> catalog
    order --> inventory
    order --> payment
    order --> notification
  end
  subgraph PG[Postgres]
    s1[(schema catalog)]
    s2[(schema inventory)]
    s3[(schema payment)]
    s4[(schema notification)]
    s5[(schema order)]
  end
  catalog --- s1
  inventory --- s2
  payment --- s3
  notification --- s4
  order --- s5
```

Mỗi module có role Postgres riêng (`<module>_app`) chỉ được truy cập schema của mình, nên truy cập chéo schema bị database từ chối. Module chỉ gọi nhau qua interface trong `internal/<module>/api.go`.

## Chạy

```sh
cp .env.example .env   # đặt mật khẩu của bạn
docker compose -f deploy/docker-compose.yml --env-file .env up -d --build
curl localhost:8080/products?limit=2
```

- API: `GET /products`, `GET /products/{id}`, `GET /inventory/{productId}`, `POST /orders`, `GET /orders/{id}`, `GET /notifications?orderId=`.
- Dữ liệu seed: `docs/seed.md`. Postgres không publish cổng ra máy để khỏi đụng Postgres có sẵn.

## Load test và số liệu

`loadtest/run.sh <label> [BASE_URL] [PEAK_VUS]` chạy k6 qua Docker. Kết quả và cách ghi số trung thực nằm ở `docs/benchmarks/README.md`.
