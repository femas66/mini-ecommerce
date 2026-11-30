# Mini E-Commerce Microservices

Backend e-commerce berbasis arsitektur microservices yang terdiri dari `auth-service`, `product-service`, `order-service`, `notification-service`, serta modul bersama `pkg/`.

---

## 1. Teknologi yang Digunakan

- **Bahasa & Web Framework**: Go 1.27, Go Fiber v2
- **Database & ORM**: PostgreSQL 16, GORM (1 database terpisah untuk setiap service)
- **Cache & Token Store**: Redis 7 (penyimpanan refresh token JWT dan cache data)
- **Message Broker**: Apache Kafka (KRaft mode) untuk komunikasi asinkron antar-service
- **Kontrak & Validasi**: Protocol Buffers / gRPC, `go-playground/validator/v10`, JWT (`golang-jwt/jwt/v5`)
- **Logger & Konfigurasi**: Logrus, Viper
- **Observability**: Prometheus (`client_golang`) dan Grafana
- **Container & Orkestrasi**: Docker, Kubernetes (Kustomize), Nginx API Gateway, OrbStack

---

## 2. Cara Kerja Projek

Seluruh permintaan HTTP dari klien masuk melalui `api-gateway` (Nginx pada port `8080`) dan diteruskan ke masing-masing service sesuai path API. Setiap service memiliki 2 proses utama: `api` (HTTP server) dan `worker` (Kafka consumer), serta database PostgreSQL sendiri.

### Diagram Arsitektur & Komunikasi Antar-Service

```mermaid
flowchart TB
    Client["Client / Frontend"] --> GW["API Gateway (Nginx :8080)"]

    GW -->|"/api/v1/auth, /api/v1/admin/users"| Auth["auth-service (:8081)"]
    GW -->|"/api/v1/products, /uploads/products"| Product["product-service (:8082)"]
    GW -->|"/api/v1/orders, /api/v1/payments"| Order["order-service (:8083)"]
    GW -->|"/api/v1/notifications"| Notif["notification-service (:8084)"]

    Auth --> DBAuth[("postgres-auth (auth_db)")]
    Product --> DBProd[("postgres-product (product_db)")]
    Order --> DBOrder[("postgres-order (order_db)")]
    Notif --> DBNotif[("postgres-notification (notification_db)")]

    Auth --> Redis[("Redis")]
    Product --> Redis
    Order --> Redis
    Notif --> Redis

    Order -. "Lookup harga produk (HTTP/gRPC)" .-> Product

    Auth -->|"Publish: auth.user.events"| Kafka["Apache Kafka"]
    Product -->|"Publish: product.events"| Kafka
    Order -->|"Publish: order.events"| Kafka

    Kafka -->|"Consume: product.events"| OrderWorker["order-worker"]
    Kafka -->|"Consume: order.events (order.completed)"| ProdWorker["product-worker"]
    Kafka -->|"Consume: auth.user.events & order.events"| NotifWorker["notification-worker"]

    OrderWorker --> DBOrder
    ProdWorker --> DBProd
    NotifWorker --> DBNotif

    Prometheus["Prometheus (:9090)"] -->|"/metrics"| Auth
    Prometheus -->|"/metrics"| Product
    Prometheus -->|"/metrics"| Order
    Prometheus -->|"/metrics"| Notif
    Prometheus -->|":9100/metrics"| OrderWorker
    Prometheus -->|":9100/metrics"| ProdWorker
    Prometheus -->|":9100/metrics"| NotifWorker
    Grafana["Grafana (:3000)"] -->|"Query PromQL"| Prometheus
```

### Alur Utama Order, Simulasi Pembayaran, Notifikasi, dan Ulasan

```mermaid
sequenceDiagram
    participant U as Pelanggan
    participant O as order-service
    participant P as product-service
    participant K as Kafka
    participant N as notification-service

    U->>O: POST /api/v1/orders (checkout + pilih metode bayar)
    O->>P: Ambil snapshot harga produk
    O-->>U: Order pending_payment + VA / QRIS / E-Wallet URL
    O->>K: Publish order.created
    K->>N: Consume order.created (kirim notifikasi)

    U->>O: POST /api/v1/payments/simulate atau /payments/webhook
    O-->>U: Payment paid + status order menjadi paid
    O->>K: Publish order.paid
    K->>N: Consume order.paid (kirim notifikasi pembayaran)

    U->>O: POST /api/v1/orders/:id/complete
    O->>K: Publish order.completed
    K->>P: Consume order.completed (catat purchase_records)
    K->>N: Consume order.completed (kirim notifikasi selesai)

    U->>P: POST /api/v1/products/:id/reviews
    P-->>U: Ulasan diterima setelah verifikasi pembelian
```

1. **auth-service** (port `8081`, database `auth_db`)
   - Menangani registrasi member, login, logout, dan rotasi refresh token JWT (disimpan di Redis).
   - Menyediakan manajemen user oleh admin/seller (hanya terdapat 2 role: `admin` dan `member`).
   - Mempublikasikan event lifecycle user (`user.registered`, `user.created`, `user.updated`, `user.deleted`) ke Kafka topik `auth.user.events`.

2. **product-service** (port `8082`, database `product_db`)
   - Menangani manajemen produk oleh `admin` (`nama`, `deskripsi`, `harga`, dan upload foto `webp`, `png`, `jpeg`, `jpg` dengan validasi magic bytes, dimensi, dan re-encode untuk keamanan file upload).
   - Menangani rating dan ulasan produk (`rating`, `tanggal`, `deskripsi`). Pelanggan hanya dapat memberi ulasan jika terbukti sudah membeli produk tersebut melalui sinkronisasi event `order.completed` dari Kafka (atau fallback gRPC ke `order-service`).
   - Mempublikasikan event produk (`product.created`, `product.updated`, `product.deleted`, `product.reviewed`) ke Kafka topik `product.events`.

3. **order-service** (port `8083`, database `order_db`)
   - Worker mengonsumsi event dari `product.events` untuk menyimpan snapshot harga dan detail produk secara lokal (dengan fallback lookup ke `product-service`).
   - Menangani checkout order (dengan dukungan `Idempotency-Key`), pembatalan, konfirmasi selesai, dan status pesanan.
   - Menyediakan simulasi payment gateway (`virtual_account`, `ewallet`, `qris`) lengkap dengan batas waktu kedaluwarsa, webhook callback bertanda tangan HMAC-SHA512 (`/api/v1/payments/webhook`), dan endpoint simulator (`/api/v1/payments/simulate`).
   - Mempublikasikan event `order.created`, `order.paid`, `order.completed`, `order.cancelled`, `payment.failed`, dan `payment.expired` ke Kafka topik `order.events`.

4. **notification-service** (port `8084`, database `notification_db`)
   - Worker mengonsumsi event dari `auth.user.events` dan `order.events` untuk menyinkronkan kontak user serta mengirim notifikasi otomatis (`in_app` dan `email` melalui SMTP atau simulasi log).
   - Menyediakan endpoint inbox notifikasi user (`list`, `unread-count` dengan cache Redis, `mark as read`, `delete`) dan pengiriman notifikasi manual oleh admin.

5. **pkg** (`github.com/femas66/mini-ecommerce/pkg`)
   - Modul bersama berisi logger, response helper, JWT manager, middleware auth/role, Prometheus metrics middleware, validator, image upload validator, dan definisi `.proto`.

6. **Observability (Prometheus dan Grafana)**
   - Setiap service API (`auth-service`, `product-service`, `order-service`, `notification-service`) menyediakan endpoint `/metrics` yang mencatat `http_requests_total`, `http_request_duration_seconds`, `http_requests_in_flight`, dan metrik runtime Go.
   - Setiap worker (`*-worker`) menyediakan endpoint `/metrics` pada port `9100`.
   - Prometheus men-scrape seluruh API dan worker secara otomatis, lalu Grafana menampilkan datanya pada dashboard bawaan `Mini E-Commerce Overview`.

---

## 3. Cara Menjalankan Projek

### Prasyarat
- OrbStack dengan fitur Docker dan Kubernetes aktif
- `kubectl` dan `make`
- Go 1.27 (jika ingin menjalankan test atau running lokal di luar Kubernetes)

### A. Menjalankan di Kubernetes (OrbStack)

1. Build seluruh Docker image untuk keempat service:
   ```bash
   make docker-build
   ```

2. Deploy seluruh infrastruktur (4 database PostgreSQL, Redis, Kafka) dan microservices ke namespace `mini-ecommerce`:
   ```bash
   make k8s-up
   ```

3. Tunggu hingga seluruh pod berstatus `Running` dan `Ready`:
   ```bash
   make k8s-wait
   make k8s-status
   ```

4. Uji akses melalui API Gateway (`http://localhost:8080`):
   ```bash
   curl http://localhost:8080/healthz
   ```
   Untuk login menggunakan akun admin bawaan pada konfigurasi development Kubernetes:
   - Email: `admin@mini-ecommerce.local`
   - Password: `AdminPassword123!`

5. Untuk menghentikan dan menghapus deployment Kubernetes:
   ```bash
   make k8s-down
   ```

### B. Mengakses Prometheus dan Grafana

Setelah menjalankan `make k8s-up` dan seluruh pod berstatus `Ready`, Prometheus dan Grafana langsung dapat diakses melalui domain internal OrbStack (atau `EXTERNAL-IP` dari `kubectl -n mini-ecommerce get svc`):

- **Grafana**
  - URL OrbStack: `http://grafana.mini-ecommerce.svc.cluster.local:3000`
  - Alternatif port-forward:
    ```bash
    kubectl -n mini-ecommerce port-forward svc/grafana 3000:3000
    ```
  - Login default: username `admin`, password `admin`
  - Buka menu **Dashboards** -> **Mini E-Commerce** -> **Mini E-Commerce Overview** untuk melihat grafik request rate, error rate (4xx/5xx), latensi p95, request in-flight, goroutine, dan heap memory.

- **Prometheus**
  - URL OrbStack: `http://prometheus.mini-ecommerce.svc.cluster.local:9090`
  - Alternatif port-forward:
    ```bash
    kubectl -n mini-ecommerce port-forward svc/prometheus 9090:9090
    ```
  - Buka menu **Status** -> **Targets** untuk memastikan seluruh service dan worker berstatus `UP`.

### C. Menjalankan Unit & Integration Test
Untuk menjalankan seluruh test Go di semua modul (`pkg`, `auth-service`, `product-service`, `order-service`, `notification-service`):
```bash
make test
```

### D. Menjalankan Service Secara Lokal (Tanpa Kubernetes)
Pastikan PostgreSQL, Redis, dan (opsional) Kafka sudah berjalan, lalu masuk ke folder masing-masing service:
```bash
cd auth-service
cp .env.example .env
# sesuaikan konfigurasi database, redis, dan kafka di .env
make run        # menjalankan HTTP API
make run-worker # menjalankan Kafka consumer worker (di terminal terpisah)
```
Ulangi langkah yang sama pada `product-service`, `order-service`, dan `notification-service` dengan port HTTP default:
- `auth-service`: `8081`
- `product-service`: `8082`
- `order-service`: `8083`
- `notification-service`: `8084`
