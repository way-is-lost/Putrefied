# Demo guide

## Run it

**GitHub Codespaces (hosted, no card needed):** on this repository choose **Code > Codespaces > Create codespace**.
The demo builds and starts by itself. When the terminal prints `DEMO READY`, open port 8080 from the **Ports** tab.
To share the link, right-click the port and set **Port Visibility** to **Public**. The username is `admin`; run
`cat ~/.putrefied-demo-password` for the password. The Codespace stops when idle; reopening it starts the demo again.

**Render (hosted, asks for a card even on the free plan):** choose **New > Blueprint** and apply `render.yaml`.
The login is `admin`; the generated password is in the service's **Environment** tab as `INITIAL_ADMIN_PASS`.

**Any Docker host:**

```bash
docker build -f deploy/Dockerfile.demo -t putrefied-demo .
docker run -p 8080:8080 -e INITIAL_ADMIN_PASS='choose-a-password' putrefied-demo
```

Open `http://localhost:8080`. Four simulated routers are registered automatically.

The free Render instance sleeps when idle, so open the URL a few minutes early. Without a persistent
disk, its database and generated keys reset whenever the instance restarts.

## Five-minute workflow

1. **Overview**: three routers backed up over SSH, all compliant.
2. **Network Map**: devices joined by shared subnets. `10.20.20.1` is deliberately configured on two
   routers, so the page reports a duplicate IP.
3. **Devices > edge-cisco > Reachability**: three TCP handshakes with round-trip time, loss and SSH banner.
4. **Backup Now**: "no config change", because the hash matches the last snapshot.
5. **Lab: enable Telnet**, then **Backup Now**: a new snapshot is saved and the device becomes non-compliant.
6. **Compare**: the exact lines that changed.
7. **Lab: restore SSH**, then **Backup Now**: compliant again.
8. **faulty-router > Backup Now**: this router accepts SSH but never replies. The job times out after
   15 seconds and is queued for retry without affecting other devices.

The Lab buttons edit the simulated router's own file. Putrefied never changes a real device.

## Limits

- The map covers IPv4 interface addresses only. It infers Layer 3 links from shared subnets and does not
  read LLDP/CDP, VLANs or VRFs, so the same address in two VRFs is reported as a duplicate.
- Reachability tests the SSH port with TCP. It is not an ICMP ping.
- Login limits are held in memory and reset when the server restarts.
