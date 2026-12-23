# Local API response time

## Test plan

Check that the API responds and that it can reach PostgreSQL. Measure the time a local client waits for each response.

| Endpoint | What it checks | Required response |
| --- | --- | --- |
| `GET /api/v1/healthz` | The Go API is running | HTTP 200 and status `ok` |
| `GET /api/v1/readyz` | The API can ping PostgreSQL | HTTP 200 and status `ready` |

Both responses must identify the app as Putrefied. See the [handlers](../../internal/api/handlers_admin.go). The run passes when every measured request meets its requirement. Latency is reported without a pass threshold.

1. Send one warm-up request per endpoint. Stop if either fails.
2. Run 50 rounds with one request per endpoint, alternating which goes first. Wait 100 ms between rounds.
3. Open a fresh client connection for each request with a three-second socket timeout. Start the timer before connecting and stop after reading the full response. Exclude JSON validation from the timing.
4. Count failed requests separately. Calculate the median and nearest-rank 95th percentile using successful requests only. With 50 successes, p95 is the 48th fastest response.

## Recorded results

On 2026-12-22, a Windows Python 3.14 client queried Putrefied 0.1.0 at commit `6d60bd4`. The React build and API shared a local HTTP reverse proxy at `127.0.0.1:8181`. The proxy, Go backend and PostgreSQL 16 ran in Ubuntu 24.04 on WSL2. The device inventory was empty.

| Endpoint | Passed | Minimum | Median | p95 | Maximum |
| --- | ---: | ---: | ---: | ---: | ---: |
| Health | 50/50 | 7.507 ms | 9.794 ms | 29.387 ms | 30.689 ms |
| Readiness | 50/50 | 8.039 ms | 10.741 ms | 30.437 ms | 31.152 ms |

[Inspect all 100 measurements](samples.csv)

The median readiness response took about 0.95 ms longer. Both measurements include local connection setup, forwarding and scheduling. The difference cannot isolate database latency. This test covers local API responsiveness only. SSH collection time, network throughput and recovery after a router outage require separate lab tests.

## Repeat the test

Use Python 3.9 or newer. The script uses the standard library and makes read-only requests to loopback addresses. Run from the repository root with Putrefied running.

For a local HTTP proxy on port 8181, run

```sh
python docs/performance/measure.py http://127.0.0.1:8181 --csv local-run.csv
```

For the default Compose setup, use the HTTPS origin and the public root certificate from your own Caddy instance.

```sh
docker compose cp proxy:/data/caddy/pki/authorities/local/root.crt ./putrefied-local.crt
python docs/performance/measure.py https://localhost --cafile putrefied-local.crt --csv compose-run.csv
```

HTTPS timings include TLS connection setup. Compare runs using the same setup. Omit `--csv` for console output alone or choose a new filename for each run. The script exits with a nonzero code if a check fails.
