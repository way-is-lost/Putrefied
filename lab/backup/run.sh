#!/usr/bin/env bash
# Run from the repository root as a non-root Linux user.
set -euo pipefail
umask 077
export PATH="${PG_BIN:-/usr/lib/postgresql/16/bin}:$PATH"
backend=$(realpath "${PUTREFIED_BIN:-./putrefied}")
router=$(realpath "${MOCK_ROUTER_BIN:-./mock-router}")
for tool in initdb pg_ctl curl openssl python3 "$backend" "$router" /usr/bin/ssh; do
    command -v "$tool" >/dev/null || { echo "Missing $tool" >&2; exit 1; }
done
# Fail before sending requests if another service owns a lab port.
python3 - <<'PYTHON'
import socket

for port in (32201, 32202, 32203, 32204, 38081):
    with socket.socket() as sock:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            sock.bind(("127.0.0.1", port))
        except OSError as error:
            raise SystemExit(f"Lab port {port} unavailable: {error}")
PYTHON

lab=$(mktemp -d /tmp/putrefied-lab.XXXXXXXX)
cleanup() {
    for pid in "${api_pid:-}" "${router_pid:-}"; do
        if [[ -n "$pid" ]]; then
            kill "$pid" 2>/dev/null || true
            wait "$pid" 2>/dev/null || true
        fi
    done
    if [[ -f "$lab/db/postmaster.pid" ]]; then
        pg_ctl -D "$lab/db" -m fast -w stop >/dev/null
    fi
    rm -rf -- "$lab"
}
trap cleanup EXIT

# PostgreSQL accepts only local connections in the private lab directory.
initdb -D "$lab/db" --auth-local=peer --auth-host=reject -E UTF8 --locale=C >/dev/null
pg_ctl -D "$lab/db" -o "-h '' -k $lab" -l "$lab/db.log" -w start >/dev/null
cp -R testdata/configs "$lab/configs"
export MOCK_USER=labuser MOCK_PASS=$(openssl rand -hex 16) MOCK_ENABLE_PASS=$(openssl rand -hex 16)
export MOCK_CONFIG_DIR="$lab/configs"
export MOCK_IOS_PORT=127.0.0.1:32201 MOCK_EOS_PORT=127.0.0.1:32202
export MOCK_JUNOS_PORT=127.0.0.1:32203 MOCK_SLOW_PORT=127.0.0.1:32204
"$router" >"$lab/router.log" 2>&1 &
router_pid=$!

export DATABASE_URL="postgres:///postgres?host=$lab"
export PUTREFIED_HTTP_ADDR=127.0.0.1:38081 PUTREFIED_MODE=all
export PUTREFIED_COOKIE_SECURE=false PUTREFIED_SCHEDULER_INTERVAL=1h
export PUTREFIED_KEK=$(openssl rand -hex 32)
export INITIAL_ADMIN_USER=labadmin INITIAL_ADMIN_PASS=$(openssl rand -hex 20)
"$backend" >"$lab/api.log" 2>&1 &
api_pid=$!
for i in {1..100}; do
    kill -0 "$api_pid" "$router_pid" || { tail -5 "$lab/api.log" "$lab/router.log" >&2; exit 1; }
    if curl --noproxy "*" --max-time 2 -fs http://127.0.0.1:38081/api/v1/readyz >/dev/null; then
        python3 lab/backup/verify.py
        exit 0
    fi
    sleep 0.2
done
echo "Lab startup timed out" >&2
exit 1
