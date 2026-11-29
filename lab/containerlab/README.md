# Tier-2 Containerlab Verification (Real Network OS Protocol Testing)

This topology verifies Putrefied's `scrapligo/v2` SSH/PTY driver against real public Network OS containers outside the Tier-1 Go mock routers.

> **Note:** Containerlab requires Linux (native Linux host or WSL2 Ubuntu with Docker Desktop WSL integration). Tier-1 verification does not depend on Tier-2.

## Prerequisites

1. Linux host or WSL2 `Ubuntu` with Docker Desktop WSL integration enabled (`Docker Desktop -> Settings -> Resources -> WSL Integration -> Ubuntu`).
2. [Containerlab](https://containerlab.dev/install/) (`clab`):
   ```bash
   bash -c "$(curl -sL https://get.containerlab.dev)"
   ```
3. *(Optional, for non-interactive deploys from Windows via `wsl -d Ubuntu`)* Allow passwordless `sudo containerlab`:
   ```bash
   echo "$USER ALL=(root) NOPASSWD: /usr/bin/containerlab" | sudo tee /etc/sudoers.d/containerlab >/dev/null
   ```

## Deploy & Verify

From WSL2 `Ubuntu` directly inside the mounted workspace (no manual copying needed):

1. Build the FRR-with-SSH and Putrefied backend images, and deploy the topology:
   ```bash
   cd /mnt/c/Users/N/Projects/AdvancedTrys/ProjectPutrified/lab/containerlab
   docker build -t putrefied-frr-ssh:latest -f Dockerfile.frr-ssh .
   docker build -t putrefied-backend:latest -f ../../deploy/Dockerfile.backend ../..
   sudo containerlab deploy -t topology.clab.yml
   ```
2. Run the Putrefied `scrapligo/v2` protocol verification script against `srl1` (`nokia_srlinux`) and `frr1` (`frr`):
   ```bash
   ./verify.sh
   ```
3. Tear down the lab cleanly when finished:
   ```bash
   sudo containerlab destroy -t topology.clab.yml --cleanup
   ```

Or run `./verify.sh` directly from Windows PowerShell against an already-deployed lab:

```powershell
wsl -d Ubuntu -- bash -lc "cd /mnt/c/Users/N/Projects/AdvancedTrys/ProjectPutrified/lab/containerlab && ./verify.sh"
```

## Optional: Arista cEOS Hook

If you have an Arista `cEOS-lab` tar archive locally:
1. Import it into Docker:
   ```bash
   docker import cEOS64-lab-*.tar.xz ceos:latest
   ```
2. Uncomment the `ceos1` node in `topology.clab.yml`, redeploy with `containerlab deploy`, and verify using vendor `arista_eos`.
