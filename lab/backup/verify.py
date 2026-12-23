"""Exercise the disposable stack started by run.sh."""

import json
import os
import time
from http.cookiejar import CookieJar
from pathlib import Path
from urllib.request import HTTPCookieProcessor, ProxyHandler, Request, build_opener


client = build_opener(ProxyHandler({}), HTTPCookieProcessor(CookieJar()))


def api(path, body=None):
    request = Request(
        "http://127.0.0.1:38081/api/v1/" + path,
        data=None if body is None else json.dumps(body).encode(),
        headers={"Content-Type": "application/json"},
    )
    with client.open(request, timeout=50) as response:
        return json.load(response)


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def backup(device, changed, count):
    start = time.monotonic()
    job = api(device + "/backup", {})
    while job["status"] in ("queued", "pending", "running", "retrying"):
        check(time.monotonic() - start < 60, "Backup timed out")
        time.sleep(0.2)
        job = api("jobs/" + str(job["id"]))
    elapsed = time.monotonic() - start
    check(job["status"] == "succeeded", f"Backup failed: {job.get('error_code', job['status'])}")
    check(job.get("changed") is changed, "Unexpected change flag")
    snapshots = api(device + "/snapshots")["items"]
    check(len(snapshots) == count, "Unexpected snapshot count")
    print(f"Backup {elapsed:.2f} s, changed={changed}, snapshots={count}")
    return job.get("snapshot_id")


def main():
    api("auth/login", {"username": "labadmin", "password": os.environ["INITIAL_ADMIN_PASS"]})
    profile = api("credentials", {
        "name": "mock-profile", "username": os.environ["MOCK_USER"], "auth_type": "password",
        "secret": os.environ["MOCK_PASS"], "enable_secret": os.environ["MOCK_ENABLE_PASS"],
    })
    for port, vendor in [(32201, "cisco_ios"), (32202, "arista_eos"), (32203, "juniper_junos")]:
        row = api("devices", {
            "name": "lab-" + vendor.replace("_", "-"), "host": "127.0.0.1",
            "port": port, "vendor": vendor, "credential_profile_id": profile["id"],
            "poll_interval_seconds": 3600, "enabled": True, "allow_legacy_ssh": False,
        })
        device = "devices/" + row["id"]
        test = api(device + "/test-ssh", {})
        check(test["success"], f"{vendor} SSH failed: {test.get('error_code')}")
        print(f"{vendor} SSH {test['duration_ms']} ms")
        if vendor == "cisco_ios":
            ios = device

    baseline = backup(ios, True, 1)
    check(api("snapshots/" + baseline)["snapshot"]["compliance_status"] == "compliant",
          "Expected compliant baseline")
    backup(ios, False, 1)
    config = Path(os.environ["MOCK_CONFIG_DIR"]) / "cisco_ios.cfg"
    original = config.read_text()
    block = "line vty 5 15\n login local\n transport input ssh"
    check(original.count(block) == 1, "Expected one matching VTY block")
    config.write_text(original.replace(block, block.replace("ssh", "telnet")))
    modified = backup(ios, True, 2)
    diff = api(f"snapshots/diff?from={baseline}&to={modified}")
    check("- transport input ssh" in diff["unified_diff"], "Missing removed SSH line")
    check("+ transport input telnet" in diff["unified_diff"], "Missing added Telnet line")
    check(diff["lines_added"] == diff["lines_removed"] == 1, "Expected a one-line change")
    print(f"Diff +{diff['lines_added']} -{diff['lines_removed']}")
    detail = api("snapshots/" + modified)
    check(detail["snapshot"]["compliance_status"] == "non_compliant", "Expected a violation")
    citations = [c for r in detail["compliance_results"]
                 if r["rule_key"] == "ios-no-telnet-vty" and not r["passed"]
                 for c in r["details"] if c["section"] == "line vty 5 15"]
    check(citations and citations[0]["line"] > 0, "Missing Telnet citation")
    print("Telnet violation on line", citations[0]["line"])
    config.write_text(original)
    restored = backup(ios, True, 3)
    check(api("snapshots/" + restored)["snapshot"]["compliance_status"] == "compliant",
          "Restored configuration still fails compliance")
    print("PASS: restored configuration is compliant")


if __name__ == "__main__":
    main()
