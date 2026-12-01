# Deploy lên Mini PC (k3s)

> Trạng thái: **chuẩn bị**. Manifest/CI chưa từng chạy trên cluster thật. Xem mục "Chưa kiểm chứng".

```mermaid
flowchart LR
  A[Push lên master] --> B[CI: gofmt, vet, test, pytest, kustomize build]
  A --> C[Release: build image theo service đổi]
  C --> D[(ghcr.io: sha-xxxxxxx + latest)]
  D --> E[kubectl apply trên Mini PC]
  E --> F[Traefik] --> G[Kong: JWT + rate limit] --> H[Service Go / AI]
  H --> I[(Postgres, RabbitMQ, Redis)]
```

Chỉ Kong nhận traffic từ Traefik. Postgres, RabbitMQ, Redis, từng service chỉ có Service nội bộ. Tunnel: xem `docs/cloudflare-tunnel.md`.

## Cấu trúc

| Đường dẫn                         | Nội dung                                                                                                                |
| --------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| `deploy/k8s/base/`                | namespace `minipc`, Postgres/RabbitMQ (StatefulSet + PVC local-path), Redis, 6 service Go (kèm `web` UI demo), ai, Kong |
| `deploy/k8s/overlays/k3s/`        | registry/owner/tag (`images:`), Ingress Traefik, host công khai                                                         |
| `deploy/k8s/secrets.example.yaml` | mẫu key secret, **không** áp dụng trực tiếp                                                                             |

## Checklist

1. **Cài k3s** (Traefik + local-path đi kèm):
   `curl -sfL https://get.k3s.io | sh -` rồi `sudo k3s kubectl get nodes`. Copy `/etc/rancher/k3s/k3s.yaml` về `~/.kube/config` nếu muốn dùng kubectl thường.
2. **Image**: sửa `OWNER` và tag trong `deploy/k8s/overlays/k3s/kustomization.yaml`.
   - Package ghcr public: không cần gì thêm.
   - Package private: `kubectl -n minipc create secret docker-registry ghcr-pull --docker-server=ghcr.io --docker-username=<user> --docker-password=<PAT read:packages>`.
   - Không dùng registry: build trên máy rồi `docker save ... | sudo k3s ctr images import -` và đặt `newName` trùng tên đã import.
3. **Host**: sửa `shop.example.com` trong `overlays/k3s/ingress.yaml` thành `PUBLIC_HOST` thật.
4. **Namespace + secret** (file env nằm ngoài git, dùng hex: `openssl rand -hex 24`):
   ```bash
   kubectl create namespace minipc
   # k8s-secrets.env: PG_OWNER_PASSWORD, PG_APP_PASSWORD, RABBITMQ_PASSWORD, JWT_SECRET, ANTHROPIC_API_KEY (tùy chọn)
   # JWT_SECRET (32+ ký tự) phải trùng giá trị trong deploy/microservices/.env dùng để render Kong ở bước 5
   kubectl -n minipc create secret generic minipc-secrets --from-env-file=k8s-secrets.env
   # hoặc thêm key vào secret có sẵn khi nâng cấp: kubectl -n minipc create secret generic minipc-secrets \
   #   --from-env-file=k8s-secrets.env --dry-run=client -o yaml | kubectl apply -f -
   # chỉ riêng JWT_SECRET: --from-literal=JWT_SECRET="$(openssl rand -hex 24)" (nhớ dùng cùng giá trị cho Kong)
   ```
5. **Render Kong** (khai báo declarative không đọc env nên phải render trước khi deploy; file chứa `JWT_SECRET`, đã gitignore):
   ```bash
   deploy/microservices/render-kong.sh      # đọc JWT_SECRET, RATE_LIMIT_PER_MIN từ deploy/microservices/.env
   kubectl -n minipc create secret generic kong-declarative \
     --from-file=kong.yml=deploy/microservices/kong.yml
   ```
   Đổi JWT hoặc rate limit: render lại, `kubectl create secret ... --dry-run=client -o yaml | kubectl apply -f -`, rồi `kubectl -n minipc rollout restart deployment/kong`.
6. **Apply** (cờ `LoadRestrictionsNone` bắt buộc vì base đọc `deploy/microservices/postgres/*` nằm ngoài thư mục k8s; `kubectl apply -k` không có cờ này):
   ```bash
   kubectl kustomize --load-restrictor=LoadRestrictionsNone deploy/k8s/overlays/k3s | kubectl apply -f -
   kubectl -n minipc get pods -w
   ```
   Service Go khởi động cùng Postgres/RabbitMQ, không có thứ tự như `depends_on` của compose: pod có thể restart vài lần tới khi dependency sẵn sàng.
7. **Smoke test** (từ chính Mini PC, bỏ qua DNS):
   ```bash
   curl -i -H 'Host: shop.example.com' http://127.0.0.1/products     # 200, public
   curl -i -H 'Host: shop.example.com' http://127.0.0.1/orders        # 401, cần JWT
   scripts/mint-jwt.sh   # token demo, rồi gọi lại với Authorization: Bearer ...
   ```
   Kiểm tra `/healthz` từng service: `kubectl -n minipc port-forward deploy/order 8080` rồi `curl localhost:8080/healthz`.
8. **Rollback**: `kubectl -n minipc rollout undo deployment/<service>` (xem `rollout history`). Rollback Kong secret = áp lại secret cũ rồi `rollout restart`. Dữ liệu Postgres không tự rollback.

## Ngân sách RAM (limit = `mem_limit` của compose)

| Thành phần                                             | Request    | Limit      |
| ------------------------------------------------------ | ---------- | ---------- |
| Postgres                                               | 192Mi      | 384Mi      |
| RabbitMQ                                               | 160Mi      | 256Mi      |
| Redis                                                  | 48Mi       | 96Mi       |
| Kong                                                   | 256Mi      | 400Mi      |
| ai                                                     | 128Mi      | 256Mi      |
| catalog, inventory, order, payment, notification (5 x) | 48Mi       | 96Mi       |
| web                                                    | 32Mi       | 64Mi       |
| **Tổng 7 service + hạ tầng trên**                      | **1096Mi** | **1936Mi** |

Chưa tính k3s (server + Traefik + CoreDNS + metrics, ước chừng 500-700Mi) và cloudflared (~30-50Mi). Máy nên có 4GB+ RAM. Không đặt CPU limit để tránh throttle; chỉ có CPU request.

Prometheus/Grafana/Jaeger (profile `obs` của compose) **không** nằm trong manifest này. OTEL: tạo ConfigMap tùy chọn
`kubectl -n minipc create configmap otel-config --from-literal=OTEL_EXPORTER_OTLP_ENDPOINT=<collector:4318>`; thiếu thì biến không được đặt.

## CI/CD

- `.github/workflows/ci.yml`: gofmt, `go vet`, `go test`, pytest cho `services/ai`, `kustomize build`.
- `.github/workflows/release.yml`: push `main` build từng image riêng khi file liên quan đổi (`cmd/<svc>`, `internal/**`, `go.mod`, `go.sum`, `Dockerfile.service`; ai: `services/ai/**`), đẩy `ghcr.io/<owner>/minipc-shop-<svc>:sha-<7 ký tự>` và `:latest`. Chạy tay (`workflow_dispatch`) build cả 7 (6 service Go gồm `web`, và ai).
- Job `deploy` **tắt mặc định**. Bật cần: biến repo `DEPLOY_ENABLED=true`, environment `production` (nên bật required reviewers), secret `KUBECONFIG_B64` do bạn tự tạo (`base64 -w0 ~/.kube/config`). Runner GitHub không với tới Mini PC sau NAT: cần self-hosted runner trong LAN hoặc VPN. Cách khác, ít rủi ro hơn: tự chạy `kubectl set image` / sửa tag overlay trên Mini PC.

## Chưa kiểm chứng

Đã làm: parse YAML, `kustomize build` (v5.5.0, dựng từ Go) trên overlay k3s ra 24 object hợp lệ về mặt YAML, parse workflow YAML.

**Chưa làm, không có gì ở đây đã chạy trên cluster thật:**

- Không chạy `kubectl apply`, `kubeconform`, hay dry-run server-side; schema k8s chưa được xác thực.
- uid/gid non-root (postgres 70, rabbitmq 100/101, redis 999, kong 1000, app 10001) và `readOnlyRootFilesystem` cho Postgres/Redis/Go/ai dựa trên hiểu biết về image, chưa thử. RabbitMQ và Kong cố ý không read-only.
- `10-roles.sh` mount từ ConfigMap mode 0555, chạy bằng uid 70: chưa thử initdb thật.
- Service Go chưa xác nhận tự retry khi DB/AMQP chưa sẵn sàng (không có initContainer chờ).
- Probe `/healthz` của ai giả định theo comment trong compose.
- Workflow GitHub Actions chưa chạy; cú pháp anchor của `dorny/paths-filter` và `exclude: service: go` chưa kiểm chứng. pytest không cài trên máy này nên test ai chưa chạy lại.
- Traefik Ingress, Cloudflare Tunnel, ghcr pull chưa thử.

## Đã kiểm chứng trên k3d (2026-12-01)

Overlay `deploy/k8s/overlays/local` đã được áp lên một cluster k3s một node tạo bằng k3d (k3s trong Docker, không phải Mini PC thật): 10 pod Running, đơn hàng đi hết Saga tới `confirmed` qua ingress Traefik rồi Kong, k6 chịu tải không pod nào bị OOM. Số đo nằm ở `docs/benchmarks/README.md` mục Phase 4.

```sh
k3d cluster create minipc --servers 1 --agents 0 -p "8090:80@loadbalancer"
for s in catalog inventory order payment notification web ai; do docker tag "minipc-ms/$s:dev" "minipc-shop-$s:local"; done
k3d image import minipc-shop-{catalog,inventory,order,payment,notification,web,ai}:local -c minipc
# tạo secret minipc-secrets và kong-declarative như mục trên, rồi:
kubectl kustomize --load-restrictor=LoadRestrictionsNone deploy/k8s/overlays/local | kubectl apply -f -
k3d cluster delete minipc   # dọn khi xong demo
```

Service `web` (UI demo, mở `http://localhost:8090/` trên k3d) được thêm sau đợt kiểm chứng này nên chưa chạy trên cluster; route Kong `/`, `/auth`, `/events`, `/config` chưa thử runtime. `JAEGER_UI_URL` tùy chọn: thêm literal vào `configMapGenerator` `minipc-config` (base/kustomization.yaml) nếu cần link Jaeger.

Vẫn chưa kiểm chứng: Mini PC thật, GitHub Actions (tài khoản đang bị khóa thanh toán), ghcr, Cloudflare Tunnel. Điểm yếu đã thấy: mỗi service Go restart 4 lần lúc khởi động vì chưa có bước chờ Postgres/RabbitMQ.
