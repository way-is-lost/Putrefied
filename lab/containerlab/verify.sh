#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

inspect_node_ip() {
  local lab_name="$1"
  local node="$2"
  local candidate ip=""
  for candidate in "clab-${lab_name}-${node}-netns" "clab-${lab_name}-${node}"; do
    ip="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "${candidate}" 2>/dev/null || true)"
    if [[ -n "${ip}" && "${ip}" != "<no value>" ]]; then
      printf '%s' "${ip}"
      return 0
    fi
  done

  if command -v containerlab >/dev/null 2>&1 && command -v python3 >/dev/null 2>&1; then
    containerlab inspect -a --format json 2>/dev/null | python3 -c "
import json, sys
data = json.load(sys.stdin)
for items in data.values():
    if not isinstance(items, list):
        continue
    for n in items:
        name = n.get('name', '')
        ip = (n.get('ipv4_address') or '').split('/')[0]
        if ip and ip != 'N/A' and ('-${node}-netns' in name or name.endswith('-${node}')):
            print(ip, end='')
            sys.exit(0)
" || true
  fi
}

LAB_NAME="putrefied-tier2"
if ! docker ps --format '{{.Names}}' | grep -q "clab-${LAB_NAME}-"; then
  if docker ps --format '{{.Names}}' | grep -q "clab-putrified-tier2-"; then
    LAB_NAME="putrified-tier2"
  fi
fi

echo "=== Inspecting Containerlab node management IPs (lab=${LAB_NAME}) ==="
SRL_IP="$(inspect_node_ip "${LAB_NAME}" "srl1")"
FRR_IP="$(inspect_node_ip "${LAB_NAME}" "frr1")"
echo "srl1 (nokia_srlinux): ${SRL_IP}"
echo "frr1 (frr):           ${FRR_IP}"

if [[ -z "${SRL_IP}" || -z "${FRR_IP}" ]]; then
  echo "ERROR: Could not resolve management IPs for srl1/frr1. Is Containerlab deployed?" >&2
  exit 1
fi

echo "=== Waiting for SSH ports on srl1 and frr1 ==="
for ip in "${SRL_IP}" "${FRR_IP}"; do
  for i in $(seq 1 35); do
    if timeout 2 bash -c "cat < /dev/null > /dev/tcp/${ip}/22" 2>/dev/null; then
      break
    fi
    sleep 2
  done
done

if ! docker image inspect putrefied-backend:latest >/dev/null 2>&1; then
  echo "=== Building putrefied-backend:latest image ==="
  docker build -t putrefied-backend:latest -f "${REPO_ROOT}/deploy/Dockerfile.backend" "${REPO_ROOT}"
fi

echo "=== Compiling Tier-2 test binary ==="
TMP_BIN_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_BIN_DIR}"' EXIT
docker run --rm -v "${REPO_ROOT}:/src" -v "${TMP_BIN_DIR}:/out" -v putrified_gomodcache:/go/pkg/mod -w /src \
  golang:1.26-bookworm go test -c -tags=tier2 -o /out/tier2.test ./internal/collector/scrapli/...

echo "=== Running Putrefied scrapligo/v2 against real Nokia SR Linux and FRR ==="
docker run --rm --network clab \
  -v "${TMP_BIN_DIR}/tier2.test:/usr/local/bin/tier2.test:ro" \
  -e "TIER2_SRL_HOST=${SRL_IP}" \
  -e "TIER2_FRR_HOST=${FRR_IP}" \
  --entrypoint /usr/local/bin/tier2.test \
  putrefied-backend:latest -test.v
