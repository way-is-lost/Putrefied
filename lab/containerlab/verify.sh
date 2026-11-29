#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"

echo "=== Inspecting Containerlab node management IPs ==="
SRL_IP="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' clab-putrified-tier2-srl1)"
FRR_IP="$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' clab-putrified-tier2-frr1)"
echo "srl1 (nokia_srlinux): ${SRL_IP}"
echo "frr1 (frr):           ${FRR_IP}"

echo "=== Waiting for SSH ports on srl1 and frr1 ==="
for ip in "${SRL_IP}" "${FRR_IP}"; do
  for i in $(seq 1 35); do
    if timeout 2 bash -c "cat < /dev/null > /dev/tcp/${ip}/22" 2>/dev/null; then
      break
    fi
    sleep 2
  done
done

echo "=== Compiling Tier-2 test binary ==="
TMP_BIN_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_BIN_DIR}"' EXIT
docker run --rm -v "${REPO_ROOT}:/src" -v "${TMP_BIN_DIR}:/out" -v putrified_gomodcache:/go/pkg/mod -w /src \
  golang:1.26-bookworm go test -c -tags=tier2 -o /out/tier2.test ./internal/collector/scrapli/...

echo "=== Running Putrified scrapligo/v2 against real Nokia SR Linux and FRR ==="
docker run --rm --network clab \
  -v "${TMP_BIN_DIR}/tier2.test:/usr/local/bin/tier2.test:ro" \
  -e "TIER2_SRL_HOST=${SRL_IP}" \
  -e "TIER2_FRR_HOST=${FRR_IP}" \
  --entrypoint /usr/local/bin/tier2.test \
  projectputrified-backend:latest -test.v
