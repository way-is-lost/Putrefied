#!/usr/bin/env bash
# Starts PostgreSQL (unless DATABASE_URL is set), the simulated routers and Putrefied.
set -euo pipefail
umask 077
: "${INITIAL_ADMIN_PASS:?set INITIAL_ADMIN_PASS}"
data=${DEMO_DATA_DIR:-/data}
configs=${DEMO_CONFIG_SOURCE:-/srv/demo-configs}
export PATH="${PG_BIN:-/usr/lib/postgresql/16/bin}:$PATH"
mkdir -p "$data/configs" "$data/run"

if [[ -z "${DATABASE_URL:-}" ]]; then
    if [[ ! -f "$data/db/PG_VERSION" ]]; then
        initdb -D "$data/db" --auth-local=peer --auth-host=reject -E UTF8 --locale=C >/dev/null
    fi
    # Small buffers so everything fits in a 512 MB free instance; local socket only.
    pg_ctl -D "$data/db" -o "-h '' -k $data/run -c shared_buffers=32MB -c max_connections=30" -w start >/dev/null
    export DATABASE_URL="postgres:///postgres?host=$data/run&pool_max_conns=10"
    trap 'pg_ctl -D "$data/db" -m fast -w stop >/dev/null' EXIT
fi

# Generate secrets once per data directory. They must survive restarts to decrypt old backups.
if [[ ! -f "$data/secrets.env" ]]; then
    {
        echo "PUTREFIED_KEK=${PUTREFIED_KEK:-$(openssl rand -hex 32)}"
        echo "MOCK_USER=lab"
        echo "MOCK_PASS=$(openssl rand -hex 16)"
        echo "MOCK_ENABLE_PASS=$(openssl rand -hex 16)"
    } >"$data/secrets.env"
    cp "$configs"/*.cfg "$data/configs/"
fi
set -a
. "$data/secrets.env"
set +a

export MOCK_CONFIG_DIR="$data/configs"
export MOCK_IOS_PORT=127.0.0.1:2201 MOCK_EOS_PORT=127.0.0.1:2202
export MOCK_JUNOS_PORT=127.0.0.1:2203 MOCK_SLOW_PORT=127.0.0.1:2204
export PUTREFIED_DEMO=true PUTREFIED_MODE=all PUTREFIED_HTTP_ADDR=":${PORT:-8080}"
export PUTREFIED_WORKERS=${PUTREFIED_WORKERS:-3} PUTREFIED_SSH_TIMEOUT=${PUTREFIED_SSH_TIMEOUT:-15s}
export INITIAL_ADMIN_USER=${INITIAL_ADMIN_USER:-admin}

mock-router & router=$!
putrefied & app=$!
trap 'kill "$app" "$router" 2>/dev/null || true' TERM INT
# If either process dies, stop so the platform restarts the container.
wait -n "$app" "$router" || true
kill "$app" "$router" 2>/dev/null || true
wait "$app" "$router" || true
