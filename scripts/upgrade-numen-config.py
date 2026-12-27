#!/usr/bin/env python3
"""Create a Numen config from a previous local config, preserving its data."""
import json
import math
from pathlib import Path
import sys

def main():
    if len(sys.argv) != 2:
        raise SystemExit("Usage: python3 scripts/upgrade-numen-config.py /path/to/old/config.numen.json")
    root = Path(__file__).resolve().parent.parent
    src = Path(sys.argv[1]).expanduser().resolve()
    dst = root / "config.numen.json"
    c = json.loads(src.read_text(encoding="utf-8"))
    if c.get("engine") != "numen" or not c.get("numen") or c.get("disablePayment") is not True or c.get("payment") is not None:
        raise SystemExit("Expected a Numen test configuration with disablePayment=true and no payment config.")
    c["numen"]["verifier"] = str(root / "bin/numen-poscan-verifier")
    c["numen"].setdefault("accounting", {"mode": "pool", "feeBps": 0, "poolMultiplier": 2, "minimumPayoutAtomic": "1000000000000000000"})
    for port, settings in c["ports"].items():
        start = settings["diff"]
        if isinstance(start, bool) or not isinstance(start, (int, float)) or not math.isfinite(start) or int(start) != start or not 1 <= start <= 2**53:
            raise SystemExit(f"Invalid share difficulty on port {port}")
        if settings.get("varDiff") is None:
            # A low-difficulty synthetic port stays fixed.
            if start >= 16384:
                settings["varDiff"] = {"minDiff": min(int(start), 65536), "maxDiff": max(int(start), 16777216), "targetTime": 5, "retargetTime": 30, "variancePercent": 0.30, "x2mode": False}
    # Existing port keeps the previous distribution policy. Add a separate
    # alternate port without overwriting any configured listener.
    policy = c["numen"]["accounting"]
    if policy.get('mode') == 'pplns': policy['mode'] = 'pool'
    if 'pplnsMultiplier' in policy: policy.setdefault('poolMultiplier', policy.pop('pplnsMultiplier'))
    for settings in c['ports'].values():
        if settings.get('rewardMode') == 'pplns': settings['rewardMode'] = 'pool'
    default_mode = policy.get("mode") or "pool"
    for settings in c["ports"].values():
        settings.setdefault("rewardMode", default_mode)
    modes = {settings["rewardMode"] for settings in c["ports"].values()}
    other = "solo" if default_mode == "pool" else "pool"
    if other not in modes:
        port = 3033
        while str(port) in c["ports"]:
            port += 1
        if port > 65535:
            raise SystemExit("No alternate port available")
        import copy
        primary = c["ports"].get("3032") or next(iter(c["ports"].values()))
        c["ports"][str(port)] = copy.deepcopy(primary)
        c["ports"][str(port)]["rewardMode"] = other
    # Do not turn on real payouts as a side effect of upgrading.
    c["numen"].setdefault("payouts", {"enabled": False, "confirmGenesis": "", "signerSocket": "", "maxBatchRecipients": 16, "maxBatchAtomic": "100000000000000000000", "maxFeeAtomic": "1000000000000000000", "reserveAtomic": "5000000000000000000", "intervalSeconds": 600})
    if c["numen"]["payouts"].get("enabled"):
        raise SystemExit("Inspect existing enabled native payout settings manually before upgrading.")
    with dst.open("x", encoding="utf-8") as f:
        json.dump(c, f, indent=2, ensure_ascii=False)
        f.write("\n")
    dst.chmod(0o600)
    print("Created config.numen.json; node RPC, genesis, reward address, journal and Redis settings preserved.")
    print("POOL/SOLO ports configured. Native payouts remain disabled. Original distribution policy is preserved.")

if __name__ == "__main__":
    main()
