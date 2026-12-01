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

## Phase 2: microservices

```mermaid
flowchart LR
  C[Client] --> K[Kong: JWT + rate limit]
  K --> O[order]
  K --> CA[catalog]
  K --> IN[inventory]
  K --> NO[notification]
  K --> AI[ai FastAPI + Claude]
  K --> W[web: giao diện demo]
  W -. nghe sự kiện .-> MQ
  CA --- R[(Redis cache)]
  O -- giá sản phẩm --> CA
  AI -- danh sách sản phẩm --> CA
  O & IN & PA[payment] & NO --- MQ{{RabbitMQ}}
  CA --- D1[(DB catalog)]
  O --- D2[(DB order)]
  IN --- D3[(DB inventory)]
  PA --- D4[(DB payment)]
  NO --- D5[(DB notification)]
```

Mỗi service có database và role Postgres riêng (cùng một instance để nhẹ máy). Chỉ Kong mở cổng ra ngoài. `web` không có database, chỉ đọc sự kiện từ RabbitMQ.

### Saga đặt hàng

```mermaid
sequenceDiagram
  participant K as Khách
  participant O as order
  participant I as inventory
  participant P as payment
  participant N as notification
  K->>O: POST /orders
  O-->>K: 202 đơn chờ xử lý
  O->>I: OrderCreated
  alt Hết hàng
    I->>O: StockRejected
    O->>N: OrderFailed
  else Còn hàng
    I->>P: StockReserved
    alt Thanh toán lỗi
      P->>I: PaymentFailed, trả kho
      P->>O: PaymentFailed
      O->>N: OrderFailed
    else Thanh toán xong
      P->>O: PaymentSucceeded
      O->>N: OrderConfirmed
    end
  end
```

Outbox: service ghi sự kiện cùng transaction với dữ liệu, một relay đẩy sang RabbitMQ nên không mất sự kiện. Inbox: bảng `processed_events` chặn xử lý trùng khi sự kiện giao lại.

```mermaid
flowchart LR
  A[Consumer nhận sự kiện] --> B{Xử lý thành công?}
  B -- Có --> C[Ack]
  B -- Không --> D{Đã lỗi 5 lần?}
  D -- Không --> E[Hàng đợi retry, chờ 2 giây rồi giao lại]
  D -- Có --> F[Hàng đợi dead]
  E --> A
```

Số lần lỗi nằm trong header `x-attempts` của message nên không mất khi service restart. Chuyển sang retry hoặc dead phải được broker xác nhận, nếu không message được trả lại hàng đợi chính. Đơn `pending` quá `ORDER_PENDING_TIMEOUT` (mặc định 15 phút, quét mỗi `ORDER_EXPIRE_INTERVAL` 30 giây) bị chuyển `failed` với lý do `timeout` và phát `OrderFailed`. Khi nhận `OrderFailed`, inventory trả kho (chỉ trả một lần cho mỗi đơn) và payment hoàn tiền nếu đã trừ, đồng thời chặn việc trừ tiền đến muộn cho đơn đó.

```sh
cd deploy/microservices && cp .env.example .env   # điền secret bằng openssl rand -hex 24
sh render-kong.sh && docker compose --env-file .env up -d --build
curl localhost:8088/products?limit=2               # không cần token
TOKEN=$(JWT_SECRET=... sh ../../scripts/mint-jwt.sh) # các route khác cần Bearer token
```

Chatbot `/ai/chat` cần `ANTHROPIC_API_KEY` trong `.env`, thiếu thì trả 503 `llm_not_configured`. Số đo Phase 1 và Phase 2 nằm ở `docs/benchmarks/README.md`.

### Giao diện demo kỹ thuật

- `web` phục vụ cửa hàng mẫu và bảng điều khiển trực tiếp: Saga từng đơn và trace chạy theo thời gian thực.
- Mở `http://localhost:8088/` (compose) hoặc `http://localhost:8090/` (k3d). Token demo lấy qua `POST /auth/demo-token`, không cần mint tay.
- Cần `JWT_SECRET` (32+ ký tự) trong `.env`; `JAEGER_UI_URL` tùy chọn để có link sang Jaeger.

```mermaid
sequenceDiagram
  participant B as Trình duyệt
  participant K as Kong
  participant W as web
  participant O as order
  participant MQ as RabbitMQ
  B->>K: POST /auth/demo-token
  K->>W: cấp JWT 1 giờ
  W-->>B: token
  B->>K: GET /events/stream (SSE)
  K->>W: giữ kết nối mở
  B->>K: POST /orders kèm token
  K->>O: kiểm JWT rồi chuyển tiếp
  O-->>B: 202 đơn chờ xử lý
  O->>MQ: OrderCreated
  MQ-->>W: mọi sự kiện Saga
  W-->>B: đẩy sự kiện đã lọc, không có tên khách
```

Trang chỉ nhận mã đơn, loại sự kiện, giờ (có mili giây), traceId và lý do lỗi; tên khách, nội dung đơn và số tiền không bao giờ rời khỏi `web`.

## Phase 3: chịu lỗi và quan sát

- Order gọi catalog qua retry (tối đa 3 lần, backoff) và circuit breaker (mở sau 5 lỗi liên tiếp, thử lại sau 10 giây). Idempotency key ở đơn hàng và inbox ở consumer chặn xử lý trùng.
- Service Go chờ Postgres khi khởi động: thử kết nối lại tối đa 30 lần, cách nhau 2 giây, giống cách chờ RabbitMQ.
- Kong đặt `retries: 1` và `connect_timeout: 2000` cho catalog: catalog chết thì `/products/*` trả 504 sau khoảng 4 giây thay vì treo lâu (đo bằng `scripts/chaos-catalog.sh`).
- Mọi service Go có `GET /metrics` (Prometheus). Trace OpenTelemetry đi xuyên cả RabbitMQ: một đơn hàng là một trace qua order, inventory, payment, notification.
- Bật Prometheus, Grafana, Jaeger: `docker compose --env-file .env --profile obs up -d` và đặt `OTEL_EXPORTER_OTLP_ENDPOINT=http://jaeger:4318` trong `.env`. Grafana và Jaeger chỉ nghe `127.0.0.1`.
- Thử chịu lỗi: `scripts/chaos-inventory.sh` và `scripts/chaos-catalog.sh` (thêm `--save` để lưu kết quả vào `docs/chaos/`).

## Phase 4: triển khai k3s

```mermaid
flowchart LR
  GH[GitHub Actions: build từng service] --> R[(ghcr.io)]
  R --> K3S
  subgraph K3S[k3s trên Mini PC]
    T[Traefik ingress] --> KG[Kong]
    KG --> S[order, catalog, inventory, payment, notification, web, ai]
    S --- PG[(Postgres)]
    S --- MQ{{RabbitMQ}}
    S --- RD[(Redis)]
  end
  CF[Cloudflare Tunnel] --> T
```

Manifest nằm ở `deploy/k8s/` (Kustomize), hướng dẫn ở `docs/deploy.md` và `docs/cloudflare-tunnel.md`. Overlay `deploy/k8s/overlays/local` đã chạy thật trên cluster k3s (k3d, trong Docker) và có số đo; chưa thử trên Mini PC, GitHub Actions hay Cloudflare Tunnel, xem `docs/deploy.md`.
