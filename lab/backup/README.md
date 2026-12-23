# Virtual router backup lab

Run a complete backup cycle on Linux or WSL2 without physical network equipment.
The lab uses real SSH sessions over loopback. The routers simulate vendor command
output using copies of the files in `testdata/configs`.

```text
verify.py --> local HTTP API --> worker --> SSH --> mock Cisco IOS
                    |                         |--> mock Arista EOS
                    v                         +--> mock Juniper Junos
             temporary PostgreSQL
```

## Run from the repository root

Use a non-root account with Go 1.26, a C compiler, PostgreSQL 16 server tools,
Python 3, OpenSSH client, OpenSSL, curl and Bash. Leave loopback ports
32201-32204 and 38081 free. The fourth mock listener is unused in this test.

```bash
export LIBSCRAPLI_CACHE_PATH="$HOME/.cache/putrefied-lab"
mkdir -p "$LIBSCRAPLI_CACHE_PATH"
go run github.com/scrapli/scrapligo/v2/build/write_libscrapli_to_cache
export PUTREFIED_BIN="$LIBSCRAPLI_CACHE_PATH/putrefied"
export MOCK_ROUTER_BIN="$LIBSCRAPLI_CACHE_PATH/mock-router"
go build -o "$PUTREFIED_BIN" ./cmd/putrefied
go build -o "$MOCK_ROUTER_BIN" ./cmd/mock-router
bash lab/backup/run.sh
```

Set `PG_BIN` if PostgreSQL tools are outside `/usr/lib/postgresql/16/bin` and
your PATH. The launcher creates a private database, generates credentials,
starts the services and runs the checks. On exit it stops its services and
removes the temporary data. A failed check exits with a nonzero status.

## Test plan and sample results

One local WSL2 run passed all three SSH checks. The API reported 342 ms for
Cisco IOS, 233 ms for Arista EOS and 281 ms for Juniper Junos.

The remaining checks use Cisco IOS. Each job must succeed with the expected
change flag and total snapshot count.

| Step | Expected result | Snapshots | Observed time |
| --- | --- | ---: | ---: |
| Back up the original config | Changed, compliant | 1 | 1.24 s |
| Repeat without edits | Unchanged, no duplicate | 1 | 0.82 s |
| Replace SSH with Telnet in the copied VTY block | Changed, non-compliant | 2 | 0.42 s |
| Restore the original file and back up again | Changed, compliant | 3 | 0.62 s |

The diff showed one removed SSH line and one added Telnet line. The
`ios-no-telnet-vty` rule identified line 57 under `line vty 5 15`.
The test only edits simulated command output. It never enables a Telnet service.

Backup times include the API request, queue wait, collection and polling every
200 ms until success. These are single-run observations on loopback. Real
network delays and physical device performance may differ.
