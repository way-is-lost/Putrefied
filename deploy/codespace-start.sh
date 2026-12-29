#!/usr/bin/env bash
# Builds and starts the demo container in GitHub Codespaces. Safe to run again.
set -euo pipefail
cd "$(dirname "$0")/.."
exec 9>/tmp/putrefied-start.lock
flock 9

pass_file="$HOME/.putrefied-demo-password"
if [[ ! -f "$pass_file" ]]; then
    (umask 077 && openssl rand -hex 8 >"$pass_file")
fi

if ! docker inspect putrefied-demo >/dev/null 2>&1; then
    docker build -f deploy/Dockerfile.demo -t putrefied-demo .
    INITIAL_ADMIN_PASS=$(cat "$pass_file") docker run -d --name putrefied-demo --restart unless-stopped \
        -p 8080:8080 -v putrefied-data:/data -e INITIAL_ADMIN_PASS putrefied-demo
fi
docker start putrefied-demo >/dev/null

for _ in {1..60}; do
    if curl -fs http://localhost:8080/api/v1/readyz >/dev/null; then
        echo "DEMO READY on port 8080. Username: admin. Password: cat $pass_file"
        exit 0
    fi
    sleep 1
done
docker logs --tail 30 putrefied-demo
echo "Demo did not become ready" >&2
exit 1
