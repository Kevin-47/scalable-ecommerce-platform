# Changelog

All notable changes to the **Scalable E-commerce Platform** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

**Author:** [kevingeorge](https://github.com/Kevin-47) (`@Kevin-47`)

---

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
