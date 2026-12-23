"""Measure Putrefied's local API latency using only Python's standard library."""

import argparse
import csv
import http.client
import json
import math
import ssl
import statistics
import sys
import time
from urllib.parse import urlsplit

CHECKS = {"healthz": "ok", "readyz": "ready"}


def probe(connect, endpoint):
    conn = connect()
    try:
        start = time.perf_counter()
        conn.request("GET", "/api/v1/" + endpoint, headers={"Connection": "close"})
        response = conn.getresponse()
        body = response.read()
        elapsed = (time.perf_counter() - start) * 1000
        if response.status != 200:
            return f"http_{response.status}", None
        data = json.loads(body)
        if not isinstance(data, dict) or data.get("app") != "Putrefied":
            return "unexpected_app", None
        if data.get("status") != CHECKS[endpoint]:
            return "unexpected_status", None
        return "ok", round(elapsed, 3)
    except (OSError, http.client.HTTPException, ValueError) as exc:
        return type(exc).__name__, None
    finally:
        conn.close()


def summarize(times):
    ordered = sorted(times)
    if not ordered:
        return "no successful samples"
    p95 = ordered[math.ceil(0.95 * len(ordered)) - 1]
    return (f"min {ordered[0]:.3f}  median {statistics.median(ordered):.3f}  "
            f"p95 {p95:.3f}  max {ordered[-1]:.3f} ms")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("origin", help="Local URL, for example https://localhost")
    parser.add_argument("--cafile", help="PEM certificate for the local HTTPS authority")
    parser.add_argument("--rounds", type=int, default=50)
    parser.add_argument("--csv", metavar="PATH", help="Create a new file with all samples")
    args = parser.parse_args()
    url = urlsplit(args.origin)
    if (url.scheme not in ("http", "https") or url.hostname not in ("127.0.0.1", "localhost", "::1")
            or url.username is not None or url.path not in ("", "/") or url.query or url.fragment):
        parser.error("Use a loopback HTTP or HTTPS origin without credentials or a path")
    if not 1 <= args.rounds <= 500:
        parser.error("Choose between 1 and 500 rounds")

    tls = ssl.create_default_context(cafile=args.cafile) if url.scheme == "https" else None

    def connect():
        if tls:
            return http.client.HTTPSConnection(url.hostname, url.port, timeout=3, context=tls)
        return http.client.HTTPConnection(url.hostname, url.port, timeout=3)

    for endpoint in CHECKS:
        result, _ = probe(connect, endpoint)
        if result != "ok":
            sys.exit(f"{endpoint} warm-up failed ({result}). Check the app and URL.")

    rows = []
    times = {endpoint: [] for endpoint in CHECKS}
    for number in range(1, args.rounds + 1):
        # Alternate which endpoint goes first.
        for endpoint in (CHECKS if number % 2 else reversed(CHECKS)):
            result, ms = probe(connect, endpoint)
            rows.append((number, endpoint, result, ms))
            if ms is not None:
                times[endpoint].append(ms)
        time.sleep(0.1)

    if args.csv:
        with open(args.csv, "x", newline="", encoding="utf-8") as output:
            writer = csv.writer(output, lineterminator="\n")
            writer.writerow(("round", "endpoint", "result", "latency_ms"))
            writer.writerows(rows)
    for endpoint, values in times.items():
        print(f"{endpoint}: {len(values)}/{args.rounds} passed  {summarize(values)}")
    return int(any(len(values) != args.rounds for values in times.values()))


if __name__ == "__main__":
    sys.exit(main())
