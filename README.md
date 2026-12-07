# Putrefied

Putrefied is a self-hosted network device configuration backup, versioning, diffing, and compliance-auditing platform. It connects to network devices over SSH in strictly read-only mode, tracks configuration changes over time, encrypts backups and credentials at rest, and evaluates configs against security policies.

## Features

- **Strictly Read-Only Collection**: Uses `scrapligo/v2` over OpenSSH to pull running configurations without ever issuing configuration-mutating commands. Supports Cisco IOS (`cisco_ios`), Arista EOS (`arista_eos`), Juniper Junos (`juniper_junos`), Nokia SR Linux (`nokia_srlinux`), and FRRouting (`frr`).
- **Smart Versioning (Normalize-to-Hash, Store-Raw)**: Strips volatile lines (timestamps, clock drift, headers) in memory to compute a SHA-256 deduplication hash. New snapshots are created only when the configuration actually changes, while the untouched raw config is preserved for disaster recovery and exact line numbers.
- **Encrypted Storage at Rest**: Compresses raw snapshots with `zstd` and encrypts both snapshots and device credentials using AES-256-GCM envelope encryption (KEK -> DEK) with per-record nonces and context-bound AAD.
- **Section-Aware Compliance Engine**: Evaluates RE2 regex policies against whole files or individual vendor config blocks (such as checking every `line vty` block independently). Includes starter policies seeded once on first boot, a live rule tester, and TOML import/export.
- **Durable Job Queue & Scheduler**: Background scheduler with jittered polling, bounded concurrent workers (`SELECT ... FOR UPDATE SKIP LOCKED`), lease heartbeats, crash recovery, and fast-fail on SSH auth errors to avoid AAA account lockouts.
- **RBAC & Audit Logging**: Local accounts with Argon2id password hashes, server-side HTTP-only session cookies, and three roles (`admin`, `operator`, `auditor`). Auditors receive line-preserving `[REDACTED]` secret scrubbing when viewing configs/diffs and are blocked (`403 Forbidden`) from downloading `.cfg` files. Sensitive actions are written to an append-only audit log.
- **Web UI**: React + TypeScript SPA with dashboard health metrics, device inventory (CRUD + CSV/JSON bulk import), snapshot history, split/unified diff viewer, compliance center, job history, user/audit administration, and theme switching.

## Architecture

```text
[ Browser ] --HTTPS (80/443)--> [ Caddy 2 Proxy (Static React SPA + /api/*) ]
                                                    |
                                              (net-internal)
                                                    v
                                [ Go Backend (--mode=all | api | worker) ]
                                       |                        |
                              SQL / Job Queue             Outbound SSH
                                       v                        v
                                [ PostgreSQL 16 ]       [ Network Devices ]
```

- **`proxy` (Caddy 2)**: Serves the compiled React frontend, terminates internal TLS, and proxies `/api/*` to the backend.
- **`backend` (Go)**: Single binary supporting `--mode=all` (default), `--mode=api`, or `--mode=worker`. API and workers coordinate solely through PostgreSQL.
- **`postgres` (PostgreSQL 16)**: Stores users, sessions, wrapped encryption keys, credential profiles, devices, encrypted snapshots, compliance rules/results, backup jobs, and append-only audit logs.
- **`mock-routers` (optional `lab` profile)**: Local Go SSH server simulating Cisco IOS, Arista EOS, Juniper Junos, and a timeout target for development and automated testing.

## Quick Start

### Prerequisites

- Docker and Docker Compose

### 1. Configure Environment

Copy the example environment file and replace the placeholder secrets before running outside a local lab:

```bash
cp .env.example .env
```

Generate a 32-byte (64 hex character) Key Encryption Key (`PUTREFIED_KEK`):

```bash
openssl rand -hex 32
```

Update `PUTREFIED_KEK`, `POSTGRES_PASSWORD`, `DATABASE_URL`, and `INITIAL_ADMIN_PASS` in `.env`.

### 2. Start the Stack

To run the core application (PostgreSQL, Go backend, Caddy proxy):

```bash
docker compose up -d --build
```

To also include the built-in mock SSH routers for testing:

```bash
docker compose --profile lab up -d --build
```

Open `https://localhost` in your browser (accept the local Caddy internal TLS certificate) and sign in with `INITIAL_ADMIN_USER` / `INITIAL_ADMIN_PASS` (default: `admin` / `ChangeMeNow123!`).

### Mock Router Lab Defaults

When running with `--profile lab`, the `mock-routers` container is reachable on the internal Docker network at hostname `mock-routers`:

| Vendor | Port | Default Credentials |
| :--- | :--- | :--- |
| `cisco_ios` | `2201` | `admin` / `admin123` (enable: `enable123`) |
| `arista_eos` | `2202` | `admin` / `admin123` (enable: `enable123`) |
| `juniper_junos` | `2203` | `admin` / `admin123` |
| Timeout test (`cisco_ios`) | `2204` | `admin` / `admin123` |

Mock config files are mounted read-only from `testdata/configs/`.

## Configuration Reference

All settings can be configured via `.env` or container environment variables:

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PUTREFIED_MODE` | `all` | Process mode: `all`, `api`, or `worker` |
| `PUTREFIED_HTTP_ADDR` | `:8080` | Internal HTTP listen address |
| `PUTREFIED_WORKERS` | `10` | Max concurrent SSH backup workers (`1-200`) |
| `PUTREFIED_SSH_TIMEOUT` | `45s` | Per-session SSH timeout (`2s-5m`) |
| `PUTREFIED_KEK` | *(required)* | 64-char hex 32-byte Key Encryption Key (or use `PUTREFIED_KEK_FILE`) |
| `PUTREFIED_COOKIE_SECURE` | `true` | Set `Secure` flag on session cookies |
| `DATABASE_URL` | *(required)* | PostgreSQL connection string |
| `INITIAL_ADMIN_USER` | `admin` | Bootstrapped admin username (used only when `users` table is empty) |
| `INITIAL_ADMIN_PASS` | *(required on empty DB)* | Bootstrapped admin password |
| `CADDY_SITE_ADDRESS` | `localhost` | Site address served by Caddy |

### Emergency Password Reset

If an admin is locked out, reset a user's password and invalidate their active sessions via CLI inside the backend container:

```bash
docker compose exec backend /usr/local/bin/putrefied reset-password --user admin --password "NewSecurePassword123!"
```

## Development & Testing

### Backend Unit Tests (Host)

Go unit tests run natively on Linux, macOS, and Windows (Windows builds use a stub collector driver since `scrapligo/v2` requires Linux):

```bash
go test -race ./...
go vet ./...
```

### Frontend Checks

```bash
cd web
npm ci
npx tsc --noEmit
npm run lint
npm run build
```

### Tier-1 Integration & Browser E2E Tests

With the lab stack running (`docker compose --profile lab up -d --build`):

```bash
# SSH smoke test inside the backend container
docker compose exec backend /usr/local/bin/smoke-test

# Playwright end-to-end browser suite
cd e2e
npm ci
npx playwright test
```

### Tier-2 Real Network OS Testing (Optional, Linux / WSL2)

To test `scrapligo/v2` against real Nokia SR Linux and FRRouting containers instead of mocks, see [lab/containerlab/README.md](lab/containerlab/README.md).

## Project Structure

```text
cmd/
  putrefied/          Main server, worker, and reset-password CLI binary
  mock-router/        Multi-port mock SSH server for Tier-1 lab testing
  smoke-test/         SSH driver smoke test runner
deploy/               Dockerfiles (backend, proxy, mock-router) and Caddyfile
e2e/                  Playwright browser end-to-end tests
internal/
  api/                HTTP router (/api/v1), RBAC/CSRF middleware, handlers, DTOs
  branding/           Centralized app name and version
  collector/          Driver interface, scrapligo/v2 driver, normalizer, secret redactor
  compliance/         RE2 section-aware compliance engine and starter TOML policies
  config/             Environment loading and startup validation
  crypto/             KEK/DEK AES-256-GCM encryption, zstd compression, Argon2id
  diff/               Myers line diff stats
  storage/            PostgreSQL repositories, SKIP LOCKED queue, embedded SQL migrations
  worker/             Backup scheduler, lease reaper, bounded worker pool, executor
lab/containerlab/     Optional Tier-2 Containerlab topology (Nokia SR Linux, FRR)
testdata/configs/     Sample device configs mounted into mock-routers
web/                  React + TypeScript + Vite + Tailwind CSS frontend
docker-compose.yml    Full stack definition (postgres, backend, proxy, lab profile)
```
