# Cloudflare Tunnel cho Mini PC

Mục tiêu: đưa **Kong** ra internet mà không mở port trên router. `cloudflared` gọi ra Cloudflare (outbound), traffic đi ngược lại qua tunnel.

```mermaid
flowchart LR
  U[Khách] --> CF[Cloudflare: TLS, DNS]
  CF -. tunnel outbound .-> T[cloudflared trên Mini PC]
  T --> TR[Traefik Ingress] --> K[Kong: JWT + rate limit] --> S[Service nội bộ]
```

JWT và rate limit **vẫn ở Kong**. Cloudflare chỉ làm TLS và DNS; đừng tắt hai lớp đó ở Kong vì tunnel không thay thế chúng.

## Không được expose

| Thành phần                        | Lý do                                                                       |
| --------------------------------- | --------------------------------------------------------------------------- |
| RabbitMQ (5672, management 15672) | broker nội bộ, mật khẩu mặc định yếu nếu lộ                                 |
| Postgres (5432)                   | chứa toàn bộ dữ liệu                                                        |
| Grafana, Prometheus, Jaeger       | dashboard không auth tốt; nếu cần, dùng Cloudflare Access hoặc port-forward |
| Service Go / ai trực tiếp         | bỏ qua JWT và rate limit                                                    |
| Kong admin API                    | đã tắt (`KONG_ADMIN_LISTEN=off`), đừng bật                                  |

Rule `ingress` của tunnel chỉ có **một** hostname trỏ tới Kong/Traefik, kết thúc bằng `http_status:404`.

## Các bước (cần tài khoản Cloudflare và domain đã trỏ nameserver về Cloudflare)

```bash
cloudflared tunnel login                      # chọn zone, tạo ~/.cloudflared/cert.pem
cloudflared tunnel create minipc-shop         # in TUNNEL_ID, tạo <TUNNEL_ID>.json (credentials)
cloudflared tunnel route dns minipc-shop shop.example.com   # CNAME tới <TUNNEL_ID>.cfargotunnel.com
```

`config.yml` (chạy bằng systemd, trỏ thẳng vào Traefik của k3s, host header giữ nguyên để Ingress khớp):

```yaml
tunnel: <TUNNEL_ID>
credentials-file: /etc/cloudflared/<TUNNEL_ID>.json
ingress:
  - hostname: shop.example.com
    service: http://127.0.0.1:80 # Traefik (k3s servicelb) trên Mini PC
  - service: http_status:404
```

Có thể trỏ thẳng Kong thay vì Traefik: `kubectl -n minipc port-forward` không bền, nên dùng Traefik như trên.

### Cách A: systemd trên Mini PC (đơn giản nhất)

```bash
sudo mkdir -p /etc/cloudflared && sudo cp config.yml ~/.cloudflared/<TUNNEL_ID>.json /etc/cloudflared/
sudo cloudflared service install
sudo systemctl enable --now cloudflared
```

### Cách B: Deployment trong k3s

```bash
kubectl -n minipc create secret generic cloudflared-credentials --from-file=credentials.json=$HOME/.cloudflared/<TUNNEL_ID>.json
```

Deployment dùng image `cloudflare/cloudflared` (ghim tag), args `tunnel --no-autoupdate --config /etc/cloudflared/config.yml run`, mount secret trên và một ConfigMap chứa `config.yml` với
`service: http://kong.minipc.svc.cluster.local:8000` (đi thẳng Kong, bỏ qua Traefik; khi đó Ingress của overlay không còn cần thiết). Manifest này **chưa** được thêm vào `deploy/k8s` vì phụ thuộc tunnel/domain của bạn.

## Kiểm tra

```bash
cloudflared tunnel info minipc-shop
curl -i https://shop.example.com/products     # 200
curl -i https://shop.example.com/orders       # 401 (JWT ở Kong)
```

## Chưa kiểm chứng

Toàn bộ tài liệu này chưa chạy với tài khoản Cloudflare thật. Lệnh `cloudflared` theo CLI chuẩn nhưng chưa thử; xem tài liệu Cloudflare cho phiên bản hiện hành. Rate limit theo IP phía Kong sẽ thấy IP của `cloudflared`, không phải IP khách, trừ khi cấu hình Kong tin header `CF-Connecting-IP` (`real_ip_header`, `trusted_ips`); chưa làm.
