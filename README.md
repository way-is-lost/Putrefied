# Putrefied

Putrefied is a self-hosted **network device configuration backup, versioning, diffing, and compliance auditing** platform.

It connects to routers and switches over SSH in **strictly read-only mode**, pulls their running configuration, detects whether anything actually changed, stores compressed and encrypted snapshots in PostgreSQL, checks configs against security rules, and provides a web interface for browsing history, comparing versions, and investigating compliance violations.

## Key Capabilities

- **Strictly Read-Only SSH Collection**: Never pushes, modifies, or commits device configurations. Built on `scrapligo/v2` over OpenSSH with support for Cisco IOS (`cisco_ios`), Arista EOS (`arista_eos`), Juniper Junos (`juniper_junos`), Nokia SR Linux (`nokia_srlinux`), and FRRouting (`frr`).
- **Change-Only Versioning (Normalize-to-Hash, Store-Raw)**: Strips volatile vendor lines (timestamps, NVRAM update headers, clock drift) in memory to compute a SHA-256 hash. A new snapshot is stored only when the meaningful config changes, while the untouched raw config is preserved for disaster recovery and accurate line numbers.
- **Encrypted Storage at Rest**: Compresses snapshots with `zstd` and encrypts both snapshots and SSH credential profiles with AES-256-GCM envelope encryption (KEK -> DEK), fresh 12-byte random nonces, and context-bound AAD.
- **Section-Aware Compliance Auditing**: Runs linear-time RE2 regex rules across whole configs or individual vendor blocks (for example, checking every `line vty` block separately). Ships with starter security rules seeded once on first boot, a live rule tester, and TOML import/export.
- **Durable Queue & Concurrent Workers**: PostgreSQL-backed job queue (`SELECT ... FOR UPDATE SKIP LOCKED`) with jittered scheduling, per-device locking, lease heartbeats, crash recovery, and fast-fail on SSH auth errors so bad credentials do not lock out device accounts.
- **Role-Based Access Control & Audit Trail**: Local users (Argon2id password hashes + server-side HTTP-only sessions) with `admin`, `operator`, and `auditor` roles. Auditors see line-preserving `[REDACTED]` secret scrubbing on configs and diffs and receive `403 Forbidden` on `.cfg` downloads. Sensitive operations are logged to an append-only audit table.
- **Network Map & IP Conflict Detection**: Reads interface addresses from the latest backups, joins devices that share a subnet, and reports any IPv4 address configured on two devices.
- **Reachability Check**: Times three TCP handshakes to a device's SSH port and shows round-trip time, loss and the SSH banner, separating network faults from login faults.
- **Login Protection**: Five failed logins for one user from one address trigger a five-minute block (`429` with `Retry-After`).
- **Web Interface**: React + TypeScript SPA featuring a health dashboard, device inventory with CSV/JSON bulk import, snapshot viewer, split/unified diff viewer, compliance center, job history, user/audit administration, and multiple UI themes.

## Screenshots

### Test a compliance rule

Open **Compliance > Rules** and select the pencil beside **Disallow Telnet on VTY lines**. This example uses the live tester with a Cisco IOS sample. It requires no device connection or changes to the saved rule.

![The ten starter rules with severity, vendor and scope](docs/screenshots/rules.png)

### Find the violation

The first VTY block allows SSH. The second allows Telnet, so the test fails and identifies line 6 in the second block.

![Failed rule test highlighting line 6 under line vty 5 15](docs/screenshots/rule-test.png)

### Verify the correction

Replace `transport input telnet` with `transport input ssh` in the sample and select **Test Rule** again. Both blocks now pass this rule.

![Passing test after both VTY blocks use SSH](docs/screenshots/rule-pass.png)

## Architecture

```text
[ Browser ] --HTTPS (80/443)--> [ Caddy 2 Proxy (React SPA + /api/*) ]
                                                 |
                                           (net-internal)
                                                 v
                             [ Go Backend (--mode=all | api | worker) ]
                                    |                        |
                           SQL / Job Queue             Outbound SSH
                                    v                        v
                             [ PostgreSQL 16 ]       [ Network Devices ]
```

| Service | Role |
| :--- | :--- |
| `proxy` | Caddy 2 serving the compiled React SPA, terminating internal TLS on ports 80/443, and proxying `/api/*` to `backend:8080`. |
| `backend` | Single Go binary running in `all` (default), `api`, or `worker` mode. API and workers coordinate solely through PostgreSQL. |
| `postgres` | PostgreSQL 16 database on an internal Docker network with a persistent `pgdata` volume. |
| `mock-routers` | Optional lab service (`--profile lab`) simulating Cisco IOS, Arista EOS, Juniper Junos, and a timeout target over SSH. |

## Quick Start

For a hosted or single-container demo with simulated routers, see the [demo guide](docs/DEMO.md).

### Requirements

- [Docker](https://docs.docker.com/get-docker/) and Docker Compose v2

### 1. Clone and Configure

```bash
git clone <repository-url>
cd <repository-folder>
cp .env.example .env
```

Before running outside a throwaway local test, generate a real 32-byte (64 hex character) Key Encryption Key and update `.env`:

```bash
openssl rand -hex 32
```

Set `PUTREFIED_KEK`, `POSTGRES_PASSWORD`, `DATABASE_URL`, and `INITIAL_ADMIN_PASS` in `.env`.

### 2. Start the Application

Core stack (PostgreSQL, backend, Caddy proxy):

```bash
docker compose up -d --build
```

Core stack + built-in mock SSH routers for trying it out without real network hardware:

```bash
docker compose --profile lab up -d --build
```

### 3. Open the Web UI

1. Visit `https://localhost` (accept Caddy's local self-signed TLS certificate).
2. Sign in with `INITIAL_ADMIN_USER` and `INITIAL_ADMIN_PASS` from `.env` (defaults: `admin` / `ChangeMeNow123!`).

If you started with `--profile lab`, you can immediately create a Credential Profile and add any of the mock routers using host `mock-routers`:

| Vendor | Host | Port | Username | Password | Enable Secret |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `cisco_ios` | `mock-routers` | `2201` | `admin` | `admin123` | `enable123` |
| `arista_eos` | `mock-routers` | `2202` | `admin` | `admin123` | `enable123` |
| `juniper_junos` | `mock-routers` | `2203` | `admin` | `admin123` | *(none)* |
| `cisco_ios` (timeout test) | `mock-routers` | `2204` | `admin` | `admin123` | `enable123` |

## Configuration

All runtime settings are passed via environment variables (see `.env.example`):

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PUTREFIED_MODE` | `all` | Execution mode: `all`, `api`, or `worker` |
| `PUTREFIED_HTTP_ADDR` | `:8080` | Internal HTTP listen address |
| `PUTREFIED_WORKERS` | `10` | Concurrent SSH worker goroutines (`1` to `200`) |
| `PUTREFIED_SSH_TIMEOUT` | `45s` | Per-session SSH timeout (`2s` to `5m`) |
| `PUTREFIED_LEASE_DURATION` | `90s` | Worker job lease duration for crash recovery |
| `PUTREFIED_SCHEDULER_INTERVAL` | `15s` | How often the scheduler checks for due devices |
| `PUTREFIED_JITTER_SECONDS` | `30` | Random delay added to scheduled polls (`0` to `300`) |
| `PUTREFIED_SESSION_TTL` | `24h` | Login session lifetime |
| `PUTREFIED_COOKIE_SECURE` | `true` | Require HTTPS for session cookies |
| `PUTREFIED_KEK` | *(required)* | 64-char hex 32-byte Key Encryption Key (or set `PUTREFIED_KEK_FILE`) |
| `DATABASE_URL` | *(required)* | PostgreSQL connection URL |
| `INITIAL_ADMIN_USER` | `admin` | Initial admin username (used only when `users` table is empty) |
| `INITIAL_ADMIN_PASS` | *(required on empty DB)* | Initial admin password |
| `CADDY_SITE_ADDRESS` | `localhost` | Site address served by Caddy |

### Resetting a Locked-Out User Password

Run the built-in CLI subcommand inside the backend container to update a password and revoke all active sessions for that user:

```bash
docker compose exec backend /usr/local/bin/putrefied reset-password --user admin --password "NewSecurePassword123!"
```

## Development & Testing

The [local API performance test](docs/performance/README.md) measures health and database readiness response times. It includes a repeatable test plan, a Python script and 100 recorded samples.

The [virtual router lab](lab/backup/README.md) checks SSH connectivity to three simulated routers and verifies backup history, configuration changes and compliance recovery on Cisco IOS.

### Host Unit Tests & Frontend Checks

Go unit tests run natively on Linux, macOS, and Windows (Windows builds compile against a stub SSH driver because `scrapligo/v2` requires Linux):

```bash
# Backend
go vet ./...
go test -race ./...

# Frontend
cd web
npm ci
npx tsc --noEmit
npm run lint
npm run build
```

### Lab Integration & Browser E2E Tests

Start the lab stack first (`docker compose --profile lab up -d --build`), then run:

```bash
# SSH driver smoke test inside the Linux backend container
docker compose exec backend /usr/local/bin/smoke-test

# Playwright end-to-end browser tests
cd e2e
npm ci
npx playwright test
```

### Real Network OS Protocol Tests (Optional, Linux / WSL2)

To verify SSH/PTY behavior against real Nokia SR Linux and FRRouting containers using Containerlab, follow [lab/containerlab/README.md](lab/containerlab/README.md).

## Repository Layout

```text
cmd/
  putrefied/          Main backend binary (API, worker, scheduler, reset-password CLI)
  mock-router/        Multi-port mock SSH server for lab and CI testing
  smoke-test/         SSH collection smoke test binary
deploy/               Dockerfiles (backend, proxy, mock-router) and Caddyfile
e2e/                  Playwright browser end-to-end test suite
internal/
  api/                REST API (/api/v1), auth/CSRF/RBAC middleware, DTOs
  branding/           App name and version constants
  collector/          Driver interface, scrapligo/v2 driver, normalizer, secret redactor
  compliance/         RE2 section-aware compliance engine and starter TOML policies
  config/             Env config parsing and fail-fast startup validation
  crypto/             KEK/DEK AES-256-GCM envelope crypto, zstd codec, Argon2id
  diff/               Myers line diff stats
  storage/            PostgreSQL repositories, SKIP LOCKED job queue, SQL migrations
  worker/             Scheduler, lease reaper, worker pool, backup executor
lab/containerlab/     Optional Containerlab topology (Nokia SR Linux & FRR)
testdata/configs/     Sample device configs mounted into mock-routers
web/                  React + TypeScript + Vite + Tailwind CSS frontend
docker-compose.yml    Full stack orchestration
```

## Contributors

| Member | Contributions |
| :--- | :--- |
| **Talha Rafiq** ([@way-is-lost](https://github.com/way-is-lost)) | Core system: SSH collection and mock routers, encrypted storage, PostgreSQL job queue, compliance engine, REST API with role-based access, React web interface, Docker Compose stack, Containerlab topology, and the original test suites and README |
| **Sibghatullah** ([@sibghatullah99](https://github.com/sibghatullah99)) | Verification and measurement: virtual router lab for SSH, backup history and compliance recovery, API and database response-time tests, and the compliance walkthrough with screenshots |
| **Usman Saleem** ([@usmansaliim](https://github.com/usmansaliim)) | Networking features and reliability: Network Map with duplicate IP detection, TCP reachability check, login rate limiting, backup and job queue fixes, and the hosted one-container demo with its guide |
