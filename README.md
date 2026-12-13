# Scalable E-commerce Platform

[![Go Version](https://img.shields.io/badge/Go-1.26.5-00ADD8?style=flat&logo=go)](https://go.dev/)
[![CI](https://github.com/Kevin-47/scalable-ecommerce-platform/actions/workflows/ci.yml/badge.svg)](https://github.com/Kevin-47/scalable-ecommerce-platform/actions/workflows/ci.yml)

A modern, production-grade e-commerce backend platform built with Go, engineered for high scalability, fault tolerance, observability, and clean maintainability. It provides a comprehensive RESTful API for managing users, product catalogs, shopping carts, orders, Stripe payments, and SendGrid email notifications.

> **Author:** [kevingeorge](https://github.com/Kevin-47) (`@Kevin-47`)  
> **Repository:** [Kevin-47/scalable-ecommerce-platform](https://github.com/Kevin-47/scalable-ecommerce-platform)

---

## Table of Contents

- [Architecture & Design](#architecture--design)
- [Features](#features)
- [Milestones & Roadmap](#milestones--roadmap)
- [Prerequisites](#prerequisites)
- [Quick Start](#quick-start)
- [Configuration](#configuration)
- [API Endpoints](#api-endpoints)
- [Project Structure](#project-structure)
- [Testing & Quality](#testing--quality)
- [Releases & Versioning](#releases--versioning)
- [Observability & Security](#observability--security)
- [Contributing](#contributing)

---

## Architecture & Design

The platform follows a **layered Clean Architecture** pattern that separates HTTP transport, business logic, data persistence, and external integrations behind well-defined Go interfaces.

```mermaid
flowchart LR
    Client([Client / Frontend / Stripe]) --> OTel[OpenTelemetry + Metrics + Logging]
    OTel --> SecHeaders[Security Headers + Request ID]
    SecHeaders --> Router[HTTP ServeMux /api/v1]
    Router --> Auth[JWT Auth + RBAC Middleware]
    Router --> Idem[Idempotency-Key Middleware]
    Router --> Webhook[Stripe Webhook Signature Check]

    Auth --> Handlers[API Handlers]
    Idem --> Handlers
    Webhook --> Handlers

    Handlers --> Services[Business Services]
    Services --> Cache[(Redis Cache & Rate Limiter)]
    Services --> Repos[Repositories]
    Repos --> PG[(PostgreSQL)]

    Services --> Stripe[Stripe API]
    Services --> SendGrid[SendGrid Email API]

    App[App /metrics] --> Prom[(Prometheus)]
```

### Core Design Principles
- **Interface-Driven Decoupling**: Every repository, cache, service, and external client (`Stripe`, `SendGrid`) is backed by an interface with generated mocks for isolated unit testing.
- **Resilient Middleware Pipeline**: Requests flow through OpenTelemetry tracing (`otelhttp`), Prometheus instrumentation, structured `slog` request logging with `X-Request-ID`, HTTP security headers, HS256 JWT authentication with RBAC (`RequireRole`), and Redis-backed `Idempotency-Key` protection.
- **Cache-Aside & Rate Limiting**: Redis powers low-latency caching with configurable TTLs, idempotent response replay on mutating endpoints, and sliding-window rate limiting on sensitive endpoints.
- **Graceful Shutdown**: Listens for `SIGINT`/`SIGTERM`, drains active HTTP connections within the configured timeout, and cleanly closes database, Redis, and OTel tracer resources.
- **Container-First Deployment**: Multi-stage `Dockerfile` produces a minimal, non-root `distroless` runtime image.

---

## Features

### Core E-commerce Capabilities
- **User Management**: Registration, bcrypt password hashing, JWT login, and authenticated profile retrieval.
- **Product Catalog**: Create, update, fetch, and paginate products with input validation and HTML sanitization.
- **Shopping Cart**: Persistent cart management with item addition and quantity updates.
- **Order Lifecycle**: Transactional order creation from cart items, order listing/lookup, and status transitions.
- **Payment Processing**: Stripe payment intent creation, payment tracking, and signature-verified Stripe webhook handling.
- **Notification System**: Transactional email notifications via SendGrid with persistent notification history.

### Platform & Operational Features
- **RESTful API + Swagger/OpenAPI**: Interactive API documentation served at `/swagger/index.html`.
- **Health Probes**: Kubernetes-ready `/livez` (liveness) and `/readyz` (readiness for Postgres, Redis, and Stripe).
- **Observability**: Prometheus `/metrics` endpoint, OpenTelemetry OTLP trace export, and JSON `slog` logging.
- **Cross-Platform Builds**: Makefile targets for Linux, macOS, and Windows (`amd64` and `arm64`).

---

## Milestones & Roadmap

### Completed Milestones
- [x] **M1 — Foundation & Core Domain**: Project layout, `cleanenv` YAML + environment configuration, PostgreSQL & Redis initialization, and domain models.
- [x] **M2 — API & Business Logic**: Full REST endpoints for Users, Products, Carts, Orders, Payments, and Notifications with JWT auth and input validation.
- [x] **M3 — External Integrations**: Stripe payment & webhook processing and SendGrid email delivery behind mockable interfaces.
- [x] **M4 — Observability & Reliability**: OpenTelemetry tracing, Prometheus metrics, `/livez` & `/readyz` health checks, and Redis rate limiting.
- [x] **M5 — Testing & CI/CD**: Unit tests across handlers, services, repositories, cache, and middleware, plus GitHub Actions CI, CodeQL, security scanning, and multi-platform release workflows.
- [x] **v1.1 — Database Migrations & Seeding**: Versioned SQL schema (`migrations/000001_init_schema.up.sql`, `.down.sql`) and local seed data (`migrations/seed.sql`).
- [x] **v1.2 — Security Headers & Idempotency Protection**: Standard HTTP security headers (`SecurityHeaders`) and Redis-backed `Idempotency-Key` middleware on order and payment creation endpoints.
- [x] **v1.3 — Role-Based Access Control (RBAC)**: `customer` and `admin` user/claim roles with `RequireRole` authorization middleware.
- [x] **v1.4 — Async Event Workers**: Redis Streams background job queue (`internal/queue`) with consumer groups, retries, dead-letter stream, and decoupled email/webhook workers.
- [x] **v1.5 — Inventory Reservations**: Optimistic-locking stock reservation (`internal/inventory`) with versioned CAS checks, TTL expiration, and PostgreSQL schema migration (`migrations/000002_inventory_reservations.up.sql`).
- [x] **v2.0 — Multi-Region & Internal Gateway**: Read-replica SQL routing (`internal/dbrouter`), Redis Pub/Sub distributed cache invalidation (`internal/cache/invalidation.go`), gRPC proto contract (`proto/ecommerce/v1/ecommerce.proto`), and internal service gateway (`internal/gateway`).

---

## Prerequisites

- **Go**: Version `1.26.5` or higher
- **PostgreSQL**: Version `12` or higher
- **Redis**: Version `6` or higher
- **Docker & Docker Compose** (optional, recommended for local stack)
- **Make** (optional, for Makefile automation)

---

## Quick Start

### 1. Clone the Repository

```bash
git clone https://github.com/Kevin-47/scalable-ecommerce-platform.git
cd scalable-ecommerce-platform
```

### 2. Run with Docker Compose (Recommended)

```bash
cp .env.example .env
docker-compose up --build
```

This starts **PostgreSQL**, **Redis**, **Prometheus** (`http://localhost:9090`), and the **API Server** (`http://localhost:8085`).

### 3. Run Locally with Go

```bash
# Copy example config and environment files
cp .env.example .env
mkdir -p config && cp config/local.yaml.example config/local.yaml

# Install dependencies and run
make deps
go run ./cmd/scalable-ecommerce-platform --config config/local.yaml
```

Once running:
- **Swagger UI**: `http://localhost:8085/swagger/index.html`
- **Liveness Probe**: `GET http://localhost:8085/livez`
- **Readiness Probe**: `GET http://localhost:8085/readyz`
- **Prometheus Metrics**: `GET http://localhost:8085/metrics`

---

## Configuration

Configuration is loaded from a YAML file (`CONFIG_PATH` env var, `--config` flag, or `./config/local.yaml` by default) and can be overridden by environment variables.

See [`.env.example`](.env.example) and [`config/local.yaml.example`](config/local.yaml.example) for the complete reference of all supported keys:
- `ENV`, `CONFIG_PATH`, `HTTP_ADDRESS`
- `PG_HOST`, `PG_PORT`, `PG_USER`, `PG_PASSWORD`, `PG_DBNAME`, `PG_SSLMODE`
- `REDIS_HOST`, `REDIS_PORT`, `REDIS_USER`, `REDIS_PASSWORD`, `REDIS_DB`
- `JWT_KEY`, `JWT_EXPIRY_HOURS`
- `STRIPE_API_KEY`, `STRIPE_WEBHOOK_SECRET`, `STRIPE_PAYMENT_METHODS`, `STRIPE_SUPPORTED_CURRENCIES`
- `API_KEY`, `FROM_EMAIL`, `FROM_NAME`, `SMSENABLED` (SendGrid)
- `OTEL_SERVICE_NAME`, `OTEL_EXPORTER_ENDPOINT`, `OTEL_TRACES_SAMPLER_ARG`
- `CACHE_DEFAULT_TTL`, `MAX_ATTEMPTS`, `WINDOW_SIZE`

---

## API Endpoints

All API routes are prefixed with `/api/v1`. Protected routes require `Authorization: Bearer <token>`.

| Domain | Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :---: | :--- |
| **Users** | `POST` | `/api/v1/users/register` | No | Register a new user account |
| **Users** | `POST` | `/api/v1/users/login` | No | Authenticate and receive JWT |
| **Users** | `GET` | `/api/v1/users/profile` | JWT | Get authenticated user profile |
| **Products** | `POST` | `/api/v1/products` | JWT | Create a new product |
| **Products** | `GET` | `/api/v1/products` | JWT | List products with pagination |
| **Products** | `GET` | `/api/v1/products/{id}` | JWT | Get product by ID |
| **Products** | `PUT` | `/api/v1/products/{id}` | JWT | Update an existing product |
| **Carts** | `GET` | `/api/v1/carts` | JWT | Get current user's cart |
| **Carts** | `POST` | `/api/v1/carts/items` | JWT | Add item to cart |
| **Carts** | `PUT` | `/api/v1/carts/items` | JWT | Update cart item quantity |
| **Orders** | `POST` | `/api/v1/orders` | JWT | Create a new order |
| **Orders** | `GET` | `/api/v1/orders` | JWT | List user's orders |
| **Orders** | `GET` | `/api/v1/orders/{id}` | JWT | Get order by ID |
| **Orders** | `PATCH` | `/api/v1/orders/{id}/status` | JWT | Update order status |
| **Payments** | `POST` | `/api/v1/payments` | JWT | Create/process a payment |
| **Payments** | `GET` | `/api/v1/payments` | JWT | List user's payments |
| **Payments** | `GET` | `/api/v1/payments/{id}` | JWT | Get payment by ID |
| **Payments** | `POST` | `/api/v1/payments/webhook` | Stripe Sig | Handle Stripe webhook events |
| **Notifications** | `POST` | `/api/v1/notifications/email` | JWT | Send an email notification |
| **Notifications** | `GET` | `/api/v1/notifications` | JWT | List user's notifications |

---

## Project Structure

```text
├── cmd/
│   └── scalable-ecommerce-platform/   # Application entry point & router setup
├── config/
│   └── local.yaml.example             # Sample YAML configuration
├── docs/                              # Generated Swagger / OpenAPI specs
├── internal/
│   ├── api/
│   │   ├── handlers/                  # HTTP handlers
│   │   └── middleware/                # JWT auth, RBAC, security headers, idempotency & logging
│   ├── cache/                         # Redis caching layer, distributed invalidation & mocks
│   ├── config/                        # Configuration loader (cleanenv)
│   ├── dbrouter/                      # Multi-region primary/read-replica SQL router
│   ├── errors/                        # Typed application error definitions
│   ├── gateway/                       # Internal RPC-style service gateway
│   ├── health/                        # Liveness & readiness probes
│   ├── inventory/                     # Optimistic-locking stock reservation service
│   ├── metrics/                       # Prometheus metrics & HTTP middleware
│   ├── models/                        # Domain models & pagination
│   ├── queue/                         # Redis Streams async event queue & worker pool
│   ├── repositories/                  # PostgreSQL & Redis data access layer
│   ├── services/                      # Core business logic
│   ├── testutils/                     # Shared HTTP test helpers
│   └── utils/                         # Helpers, timeouts, & response writers
├── pkg/
│   ├── sendgrid/                      # SendGrid email client & mocks
│   └── stripe/                        # Stripe payment client & mocks
├── prometheus/                        # Prometheus scrape configuration
├── migrations/                        # PostgreSQL schema migrations & seed SQL
├── proto/                             # gRPC / Protobuf service contracts
├── docker-compose.yml                 # Local multi-container stack
├── Dockerfile                         # Multi-stage distroless container build
└── Makefile                           # Build, test, lint, and release tasks
```

---

## Testing & Quality

```bash
# Run all unit tests with race detection
go test -race -cover ./...

# Run via Makefile
make test
make test-coverage
make vet
make lint
make build
```

---

## Releases & Versioning

This project follows [Semantic Versioning](https://semver.org/) and documents all releases in [CHANGELOG.md](CHANGELOG.md).

### Pre-built Binaries

Every `v*.*.*` tag triggers [`.github/workflows/release.yml`](.github/workflows/release.yml) to publish a GitHub Release with pre-built binaries and SHA-256 checksums:
- `scalable-ecommerce-platform-linux-amd64`
- `scalable-ecommerce-platform-linux-arm64`
- `scalable-ecommerce-platform-darwin-amd64`
- `scalable-ecommerce-platform-darwin-arm64`
- `scalable-ecommerce-platform-windows-amd64.exe`
- `checksums.txt`

Verify a downloaded binary with:

```bash
sha256sum -c checksums.txt --ignore-missing
```

### Publishing a New Release

```bash
git tag -a v1.1.0 -m "Release v1.1.0"
git push origin v1.1.0
```

---

## Observability & Security

- **Metrics**: Prometheus scrapes `/metrics` (configured in `prometheus/prometheus.yaml`).
- **Distributed Tracing**: OpenTelemetry OTLP/HTTP trace exporter with configurable sampling ratio.
- **Structured Logging**: JSON logs via Go's standard `log/slog` enriched with user and request context.
- **Security Controls**: HS256 JWT validation, RBAC (`RequireRole`), HTTP security headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy`), Redis-backed `Idempotency-Key` replay protection, bcrypt password hashing, `bluemonday` HTML sanitization, `go-playground/validator` input validation, parameterized SQL queries, and Redis-backed rate limiting. See [SECURITY.md](SECURITY.md) for vulnerability reporting.
- **Automated CI & Security Scanning**: GitHub Actions runs `golangci-lint`, `go vet`, `go test -race`, cross-platform builds, `CodeQL`, `gosec`, and `govulncheck`.

---

## Contributing

1. Fork the repository (`https://github.com/Kevin-47/scalable-ecommerce-platform`)
2. Create a feature branch (`git checkout -b feature/your-feature`)
3. Commit your changes and ensure `go test ./...` and `go vet ./...` pass
4. Open a Pull Request

---

Maintained by **kevingeorge** (`@Kevin-47`).
