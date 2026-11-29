# Tier-2 Containerlab Verification (Real Network OS Protocol Testing)

This topology verifies Putrified's `scrapligo/v2` SSH/PTY driver against real public Network OS containers outside the Tier-1 Go mock routers.

> **Note:** Containerlab requires Linux (native Linux host or WSL2 Ubuntu with Docker integration). Tier-1 verification does not depend on Tier-2.

## Prerequisites

1. Linux host or WSL2 Ubuntu with Docker Engine / Docker Desktop integration enabled (`Docker Desktop -> Settings -> Resources -> WSL Integration -> Ubuntu`).
2. [Containerlab](https://containerlab.dev/install/) (`clab`):
   ```bash
   bash -c "$(curl -sL https://get.containerlab.dev)"
   ```

## Deploy & Verify

1. Build the FRR-with-SSH image and deploy the topology:
   ```bash
   cd lab/containerlab
   docker build -t putrified-frr-ssh:latest -f Dockerfile.frr-ssh .
   sudo containerlab deploy -t topology.clab.yml
   ```
2. Run the Putrified `scrapligo/v2` protocol verification script against `srl1` (`nokia_srlinux`) and `frr1` (`frr`):
   ```bash
   ./verify.sh
   ```
3. Tear down the lab cleanly when finished:
   ```bash
   sudo containerlab destroy -t topology.clab.yml --cleanup
   ```

## Optional: Arista cEOS Hook

If you have an Arista `cEOS-lab` tar archive locally:
1. Import it into Docker:
   ```bash
   docker import cEOS64-lab-*.tar.xz ceos:latest
   ```
2. Uncomment the `ceos1` node in `topology.clab.yml`, redeploy with `containerlab deploy`, and verify using vendor `arista_eos`.
