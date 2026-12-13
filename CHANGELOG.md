# Changelog

All notable changes to the **Scalable E-commerce Platform** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

**Author:** [kevingeorge](https://github.com/Kevin-47) (`@Kevin-47`)

---

## [2.0.0] - 2026-12-13

### Added
- **Multi-Region Read-Replica Routing (`internal/dbrouter`)**: Round-robin healthy read-replica selection with automatic primary fallback and regional metadata.
- **Distributed Cache Invalidation (`internal/cache/invalidation.go`)**: Redis Pub/Sub cross-region key eviction with origin deduplication.
- **Internal Service Gateway & gRPC Contract (`proto/ecommerce/v1/ecommerce.proto`, `internal/gateway`)**: Protobuf service definitions (`ProductService`, `OrderService`, `InventoryService`) and service-token-authenticated internal HTTP/RPC gateway endpoints.

## [1.5.0] - 2026-12-13

### Added
- **Inventory Reservations (`internal/inventory`)**: Optimistic-locking (`Version` CAS) stock reservation during checkout with automatic conflict retries, `Confirm` / `Release` lifecycle transitions, and TTL-based stale reservation expiration.
- **Database Migration (`migrations/000002_inventory_reservations.up.sql`, `.down.sql`)**: Added `products.version` column and `inventory_reservations` table with expiration and lookup indexes.

## [1.4.0] - 2026-12-13

### Added
- **Async Event Workers (`internal/queue`)**: Redis Streams job queue (`Enqueue`, `Consume`, `Ack`, `RetryOrDeadLetter`) with consumer groups, dead-letter stream (`:dlq`), `WorkerPool`, and decoupled SendGrid email notification handler.

## [1.0.0] - 2026-12-13

Initial production-ready release of the **Scalable E-commerce Platform** REST API, observability stack, and CI/CD release pipeline.

### Added
- **Core E-commerce Domains**:
  - **Users**: Account registration with bcrypt password hashing, JWT (HS256) login, and authenticated profile retrieval.
  - **Products**: Catalog CRUD, pagination, input validation (`go-playground/validator`), and HTML sanitization (`bluemonday`).
  - **Carts**: Persistent shopping cart management with item addition and quantity updates.
  - **Orders**: Transactional order creation from cart items, order history listing, lookup, and status updates.
  - **Payments**: Stripe PaymentIntent creation, payment tracking, and signature-verified Stripe webhook handling.
  - **Notifications**: Transactional email notifications via SendGrid with persistent notification history.
- **Security & Access Control**:
  - Role-Based Access Control (`RoleCustomer`, `RoleAdmin`) on user/JWT claims with `RequireRole` middleware.
  - HTTP security headers middleware (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `X-XSS-Protection`, `Permissions-Policy`, `Cache-Control`).
  - Redis-backed sliding-window rate limiting and `Idempotency-Key` replay protection on `POST /api/v1/orders` and `POST /api/v1/payments`.
- **Database Migrations & Seeding**:
  - PostgreSQL schema migrations (`migrations/000001_init_schema.up.sql`, `migrations/000001_init_schema.down.sql`) and local seed data (`migrations/seed.sql`).
- **Observability & Operations**:
  - Kubernetes-ready `/livez` and `/readyz` health probes (PostgreSQL, Redis, Stripe).
  - Prometheus `/metrics` endpoint, OpenTelemetry OTLP/HTTP distributed tracing, and structured JSON `slog` logging with `X-Request-ID` correlation.
  - Interactive Swagger / OpenAPI UI at `/swagger/index.html`.
- **Build, Container & CI/CD**:
  - Multi-stage `distroless` `Dockerfile` and `docker-compose.yml` (PostgreSQL, Redis, Prometheus, API Server).
  - GitHub Actions pipelines for `golangci-lint`, `go vet`, `go test -race`, cross-platform builds, `gosec`, `govulncheck`, `CodeQL`, and automated `v*.*.*` GitHub Releases with SHA-256 `checksums.txt`.

[1.0.0]: https://github.com/Kevin-47/scalable-ecommerce-platform/releases/tag/v1.0.0
