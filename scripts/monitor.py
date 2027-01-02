"""Local-only exporter and opt-in operator alerts. No wallet or signer access."""

import json, time, threading, os, ssl, smtplib, urllib.request, urllib.parse, sys, math, re
from pathlib import Path
from email.message import EmailMessage
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


http = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())


def get(url):
    with http.open(url, timeout=6) as f:
        return json.loads(f.read(4194304))


def sample(c, now, fetch=get):
    base = c.get("api", "http://127.0.0.1:20000")
    if not re.fullmatch(r"https?://(127\.0\.0\.1|localhost):[0-9]+", base):
        raise ValueError("loopback API required")
    p = fetch(base + "/api/pool")
    a = fetch(base + "/api/accounting")
    b = fetch(base + "/api/blocks")
    issues = set()
    net = p.get("network") or {}
    if (
        net.get("status") != "available"
        or now - net.get("updatedAt", 0) > 120
        or not b.get("chainReady")
        or b.get("bestHeight", 0) - b.get("finalizedHeight", 0) > 60
    ):
        issues.add("node_sync")
    if (
        a.get("runtimeStatus") != "ready"
        or not a.get("payoutCallReady")
        or now - a.get("runtimeCheckedAt", 0) > 180
    ):
        issues.add("runtime_review")
    if (
        a.get("payoutStatus") in ("degraded", "review", "disabled")
        or a.get("reviewBlocks", 0) > 0
    ):
        issues.add("payout_review")
    if not p.get("activeWorkerCount", 0) and c.get("expectMiners", False):
        issues.add("no_workers")
    for i, m in enumerate(c.get("watch", [])):
        v = fetch(base + "/api/miner/" + urllib.parse.quote(m["wallet"], safe=""))
        if m["rig"] not in (v.get("activeRigs") or []):
            issues.add("worker_offline_" + str(i + 1))
    return {
        "up": 1,
        "workers": p.get("activeWorkerCount", 0),
        "hashrate": p.get("hashrate5min", 0),
        "finalized_height": b.get("finalizedHeight", 0),
        "pending_batches": a.get("pendingPaymentBatches", 0),
        "review_blocks": a.get("reviewBlocks", 0),
        "runtime_spec": a.get("runtimeSpecVersion", 0),
        "runtime_transaction_version": a.get("runtimeTransactionVersion", 0),
        "payout_ready": int(bool(a.get("payoutCallReady"))),
        "rejected_10m": (p.get("shareStats10min") or {}).get("rejected", 0),
    }, issues


def deliver(c, channel, message):
    if channel == "telegram":
        cfg = c[channel]
        body = urllib.parse.urlencode(
            {"chat_id": cfg["chat"], "text": message}
        ).encode()
        with http.open(
            "https://api.telegram.org/bot" + cfg["token"] + "/sendMessage",
            body,
            timeout=10,
        ) as r:
            if not json.loads(r.read(65536)).get("ok"):
                raise ValueError("Telegram refused")
    else:
        cfg = c[channel]
        mail = EmailMessage()
        mail["From"] = cfg["from"]
        mail["To"] = cfg["to"]
        mail["Subject"] = "Numen Pool RC6"
        mail.set_content(message)
        with smtplib.SMTP_SSL(
            cfg["host"],
            int(cfg.get("port", 465)),
            timeout=10,
            context=ssl.create_default_context(),
        ) as s:
            if cfg.get("user"):
                s.login(cfg["user"], cfg["password"])
            s.send_message(mail)


class Alerts:
    def __init__(self):
        self.counts = {}
        self.sent = {}

    def tick(self, c, issues, send=deliver):
        if "api_unavailable" in issues:
            issues = issues | set().union(*self.sent.values())
        self.counts = {x: self.counts.get(x, 0) + 1 for x in issues}
        stable = {
            x for x, n in self.counts.items() if n >= max(1, int(c.get("after", 3)))
        }
        for channel in ["telegram", "email"]:
            if not c.get(channel):
                continue
            old = self.sent.setdefault(channel, set())
            for x in sorted(stable - old | (old - issues)):
                try:
                    send(
                        c,
                        channel,
                        "Numen Pool " + ("ALERT " if x in stable else "OK ") + x,
                    )
                except Exception:
                    print("Delivery failed:", channel, flush=True)
                    continue
                if x in stable:
                    old.add(x)
                else:
                    old.remove(x)


metrics = b"numen_up 0\n"


class Metrics(BaseHTTPRequestHandler):
    def do_GET(self):
        if self.path != "/metrics":
            self.send_error(404)
            return
        body = metrics
        self.send_response(200)
        self.send_header("Content-Type", "text/plain; version=0.0.4")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


def main():
    global metrics
    path = Path(sys.argv[1])
    if path.stat().st_mode & 0o077:
        raise SystemExit("monitor.json must be private")
    c = json.loads(path.read_text())
    alerts = Alerts()
    last = None
    progress = time.monotonic()
    srv = ThreadingHTTPServer(("127.0.0.1", int(c.get("port", 9216))), Metrics)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    while True:
        try:
            values, issues = sample(c, time.time())
            if last != values["finalized_height"]:
                last = values["finalized_height"]
                progress = time.monotonic()
            if time.monotonic() - progress > 180:
                issues.add("finality_stalled")
        except Exception:
            values, issues = {"up": 0}, {"api_unavailable"}
        values["alerts"] = len(issues)
        metrics = "".join(
            f"numen_{k} {v}\n"
            for k, v in values.items()
            if isinstance(v, (int, float)) and math.isfinite(v)
        ).encode()
        alerts.tick(c, issues)
        time.sleep(max(10, int(c.get("interval", 30))))


if __name__ == "__main__":
    main()
