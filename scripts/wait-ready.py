"""Read-only local process and API readiness check, with bounded retries."""
import argparse
import http.client
import json
import os
import subprocess
import time


def probe(pid, binary, port, tls):
    if not pid:
        pid = int(subprocess.check_output(
            ["systemctl", "show", "-p", "MainPID", "--value", "numen-pool"],
            timeout=3, text=True).strip())
    exe = f"/proc/{pid}/exe"
    if pid <= 1 or not os.path.samefile(exe, binary):
        return False
    factory = http.client.HTTPSConnection if tls else http.client.HTTPConnection
    conn = factory("127.0.0.1", port, timeout=3)
    try:
        conn.request("GET", "/api/accounting")
        res = conn.getresponse()
        if res.status != 200:
            return False
        a = json.loads(res.read(131072))
        return (isinstance(a, dict) and a.get("runtimeStatus") == "ready"
                and a.get("payoutStatus") == "ready" and a.get("payoutCallReady") is True
                and a.get("reviewBlocks") == 0 and a.get("pendingPaymentBatches") == 0
                and os.path.samefile(exe, binary))
    finally:
        conn.close()


def wait(check, seconds, sleep=time.sleep, clock=time.monotonic):
    end = clock() + seconds
    while clock() < end:
        try:
            if check():
                return True
        except (OSError, ValueError, subprocess.SubprocessError, http.client.HTTPException):
            pass
        sleep(min(1, max(0, end - clock())))
    return False


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--pid", type=int, help="otherwise resolve systemd MainPID on every retry")
    p.add_argument("--binary", default="bin/numen-pool")
    p.add_argument("--port", type=int, default=20000)
    p.add_argument("--tls", action="store_true", help="require a trusted certificate for 127.0.0.1")
    p.add_argument("--timeout", type=int, default=120)
    args = p.parse_args()
    if not wait(lambda: probe(args.pid, args.binary, args.port, args.tls), args.timeout):
        raise SystemExit("Readiness timed out. Check process, API transport and accounting.")
    print("PASS: local pool and accounting ready")
