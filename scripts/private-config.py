#!/usr/bin/env python3
"""Local configuration only. .env values are JSON strings, never shell executed."""

import argparse, hashlib, json, os, re, tempfile, ipaddress
from urllib.parse import urlsplit
from pathlib import Path
from decimal import Decimal, getcontext
getcontext().prec = 80

ROOT = Path(__file__).resolve().parent.parent
ENV = ROOT / ".env"
CONFIG = ROOT / "config.numen.json"
KEYS = (
    "POOL_NAME",
    "POOL_WALLET_ADDRESS",
    "POOL_FEE_PERCENT",
    "NODE_RPC_URL",
    "JOURNAL_PATH",
    "MINIMUM_PAYOUT_NUMN",
    "PAYOUT_INTERVAL_MINUTES",
    "SOLO_FEE_PERCENT",
    "POOL_LOGO",
    "DAILY_SIGN_LIMIT_NUMN",
    "POOL_PUBLIC_HOST",
)


EXTRA_KEYS = ("AUTO_PAYOUT_ENABLED","MAX_BATCH_NUMN","MAX_BATCH_RECIPIENTS","MAX_FEE_NUMN","RESERVE_NUMN","POOL_WINDOW_MULTIPLIER","MINER_MINIMUMS_JSON","DAILY_PAYOUT_ENABLED","DAILY_MINIMUM_PAYOUT_NUMN")

def address_valid(s):
    alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
    if not 1 <= len(s) <= 64:
        return False
    try:
        n = 0
        for c in s:
            n = n * 58 + alphabet.index(c)
        b = b"\0" * (len(s) - len(s.lstrip("1"))) + n.to_bytes(
            (n.bit_length() + 7) // 8, "big"
        )
        return (
            len(b) == 36
            and b[:2]
            == bytes([((14240 & 252) >> 2) | 64, (14240 >> 8) | ((14240 & 3) << 6)])
            and hashlib.blake2b(b"SS58PRE" + b[:34]).digest()[:2] == b[34:]
        )
    except ValueError:
        return False


def read_env(path):
    out = {}
    for line in path.read_text().splitlines():
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        k, sep, v = line.partition("=")
        if not sep or k not in KEYS + EXTRA_KEYS or k in out:
            raise ValueError("Unknown or duplicate configuration key")
        out[k] = json.loads(v)
        if not isinstance(out[k], str):
            raise ValueError("Expected quoted string")
    for k, v in {
        "DAILY_SIGN_LIMIT_NUMN": "172800",
        "POOL_PUBLIC_HOST": "",
        "POOL_LOGO": "",
        "MINIMUM_PAYOUT_NUMN": "1",
        "PAYOUT_INTERVAL_MINUTES": "10",
        "SOLO_FEE_PERCENT": out.get("POOL_FEE_PERCENT", "1"),
    }.items():
        out.setdefault(k, v)
    # Accept legacy files with their previously valid interval, but migrate it
    # to the fixed protocol value. Other financial settings remain untouched.
    if re.fullmatch(r"[0-9]{1,4}",out["PAYOUT_INTERVAL_MINUTES"]) and 1<=int(out["PAYOUT_INTERVAL_MINUTES"])<=1440:
        out["PAYOUT_INTERVAL_MINUTES"]="10"
    if not set(KEYS).issubset(out):
        raise ValueError("Missing configuration keys")
    return out


def write_private(path, text):
    if path.is_symlink():
        raise ValueError("Refusing symlink: " + str(path))
    fd, tmp = tempfile.mkstemp(dir=path.parent, prefix=".private-")
    try:
        with os.fdopen(fd, "w") as f:
            f.write(text)
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp, path)
    finally:
        if os.path.exists(tmp):
            os.unlink(tmp)


def write_private_bytes(path, data):
    fd, tmp = tempfile.mkstemp(dir=path.parent, prefix=".private-")
    try:
        with os.fdopen(fd, "wb") as f:
            f.write(data)
        os.replace(tmp, path)
    finally:
        if os.path.exists(tmp):
            os.unlink(tmp)


def validate_field(key, value, values, base):
    if key == "POOL_WALLET_ADDRESS" and not address_valid(value):
        raise ValueError("Enter a valid Numen public SS58 address")
    if key == "POOL_NAME" and (not value.strip() or len(value) > 100 or not value.isprintable()):
        raise ValueError("Use 1–100 printable characters")
    if key in ("POOL_FEE_PERCENT", "SOLO_FEE_PERCENT"):
        if not re.fullmatch(r"[0-9]+(?:\.[0-9]{1,2})?", value) or not 0 <= Decimal(value) <= 100:
            raise ValueError("Enter a percentage from 0 to 100 with up to two decimals")
    if key == "NODE_RPC_URL":
        u = urlsplit(value)
        if u.scheme != "http" or not u.hostname or u.username or u.password or u.fragment or u.query or any(c.isspace() for c in value) or u.port == 0 or (u.hostname != "localhost" and not ipaddress.ip_address(u.hostname).is_loopback):
            raise ValueError("Enter a private loopback HTTP node URL without credentials, query or fragment")
    if key == "POOL_PUBLIC_HOST" and value:
        try:
            ipaddress.IPv4Address(value)
        except ValueError:
            if len(value) > 253 or re.fullmatch(r"[0-9.]+", value) or not all(re.fullmatch(r"[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?", x) for x in value.split(".")):
                raise ValueError("Enter a DNS hostname or IPv4 without scheme or port")
    if key in ("MINIMUM_PAYOUT_NUMN", "DAILY_SIGN_LIMIT_NUMN"):
        if not re.fullmatch(r"[0-9]+(?:\.[0-9]{1,18})?", value):
            raise ValueError("Enter a NUMN amount with up to 18 decimals")
        from decimal import localcontext
        with localcontext() as ctx:
            ctx.prec = 80
            n = Decimal(value) * 10**18
            if not 0 <= n < 2**128 or (key == "MINIMUM_PAYOUT_NUMN" and n == 0):
                raise ValueError("Amount outside supported range")
            if key == "MINIMUM_PAYOUT_NUMN" and n > Decimal(base["numen"]["payouts"]["maxBatchAtomic"]):
                raise ValueError("Amount exceeds maximum batch payout")
            if key == "DAILY_SIGN_LIMIT_NUMN" and n > 172800 * 10**18:
                raise ValueError("Daily limit must be between 0 and 172800 NUMN")
            if key == "DAILY_SIGN_LIMIT_NUMN" and n != 0 and Decimal(value) < Decimal(values["MINIMUM_PAYOUT_NUMN"]):
                raise ValueError("Daily limit must be at least the minimum payout")
    if key == "PAYOUT_INTERVAL_MINUTES" and value != "10":
        raise ValueError("POOL payout interval is fixed at 10 minutes")
    if key == "JOURNAL_PATH":
        p = Path(value)
        if not p.is_absolute() or p.is_symlink() or (p.exists() and not p.is_file()):
            raise ValueError("Enter an absolute regular file path")
        parent = p.parent
        while not parent.exists():
            parent = parent.parent
        if not parent.is_dir() or not os.access(parent, os.W_OK):
            raise ValueError("Journal parent must be writable")
    if key == "POOL_LOGO" and value:
        import struct
        p = Path(value).expanduser()
        if not p.is_file() or p.stat().st_size > 2*1024*1024:
            raise ValueError("Choose an existing PNG file up to 2 MiB")
        with p.open("rb") as f:
            h = f.read(24)
        if len(h) != 24 or h[:8] != b"\x89PNG\r\n\x1a\n" or h[12:16] != b"IHDR" or not all(1 <= x <= 1024 for x in struct.unpack(">II", h[16:24])):
            raise ValueError("Invalid PNG header or dimensions")


def daily_minimum(value, regular):
    if not re.fullmatch(r"[0-9]{1,39}(?:\.[0-9]{1,18})?", value):
        raise ValueError("Enter a positive NUMN amount with up to 18 decimal places")
    if not 0 < Decimal(value) <= Decimal(regular):
        raise ValueError("Daily minimum must be positive and no higher than the normal POOL minimum")
    return str(int(Decimal(value) * 10**18))


def ask_daily(values):
    print("\nOptional daily POOL payment at 00:00 UTC. Normal 10-minute POOL and SOLO rules stay in effect.")
    while True:
        choice = input("Enable daily automatic payouts? [y/N]: ").strip().lower()
        if choice in ("", "n", "no", "y", "yes"):
            break
        print("Enter Y or N.")
    enabled = choice in ("y", "yes")
    values["DAILY_PAYOUT_ENABLED"] = "true" if enabled else "false"
    regular = values["MINIMUM_PAYOUT_NUMN"]
    default = regular if Decimal(regular) < Decimal("0.1") else "0.1"
    if enabled:
        while True:
            value = input(f"Daily automatic payout minimum (NUMN) [{default}]: ").strip() or default
            try:
                daily_minimum(value, regular)
                default = value
                break
            except ValueError as exc:
                print(exc)
    values["DAILY_MINIMUM_PAYOUT_NUMN"] = default


def render(values, base):
    # Optional extended values are generated by export. Old .env files remain valid.
    pay=base["numen"]["payouts"]
    for key,field in (("MAX_BATCH_NUMN","maxBatchAtomic"),("MAX_FEE_NUMN","maxFeeAtomic"),("RESERVE_NUMN","reserveAtomic")):
        if key in values:
            v=values[key]
            if not re.fullmatch(r"[0-9]+(?:\.[0-9]{1,18})?",v): raise ValueError("Invalid "+key)
            atomic=Decimal(v)*10**18
            if not 0<atomic<2**128:raise ValueError("Amount outside supported range")
            pay[field]=str(int(atomic))
    for key,field,low,high,obj in (("MAX_BATCH_RECIPIENTS","maxBatchRecipients",1,64,pay),("POOL_WINDOW_MULTIPLIER","poolMultiplier",1,20,base["numen"]["accounting"])):
        if key in values:
            v=values[key]
            if not re.fullmatch(r"[0-9]+",v) or not low<=int(v)<=high:raise ValueError("Invalid "+key)
            obj[field]=int(v)
    if "AUTO_PAYOUT_ENABLED" in values and values["AUTO_PAYOUT_ENABLED"] not in ("true","false"): raise ValueError("Invalid AUTO_PAYOUT_ENABLED")
    for key in KEYS:
        validate_field(key, values[key], values, base)
    if not address_valid(values["POOL_WALLET_ADDRESS"]):
        raise ValueError("Invalid Numen SS58 address")
    fee = Decimal(values["POOL_FEE_PERCENT"]) * 100
    if not fee.is_finite() or not 0 <= fee <= 10000 or fee != fee.to_integral_value():
        raise ValueError("Fee must be 0–100%, maximum two decimals")
    if not values["POOL_NAME"].strip() or len(values["POOL_NAME"]) > 100:
        raise ValueError("Invalid pool name")
    if not re.match(r"^https?://[^\s]+$", values["NODE_RPC_URL"]):
        raise ValueError("Expected HTTP(S) RPC URL")
    if not Path(values["JOURNAL_PATH"]).is_absolute():
        raise ValueError("Journal path must be absolute")
    flag = values.get("DAILY_PAYOUT_ENABLED", "true" if pay.get("dailyPayoutEnabled", False) else "false")
    if flag not in ("true", "false"):
        raise ValueError("DAILY_PAYOUT_ENABLED must be true or false")
    daily_value = values.get("DAILY_MINIMUM_PAYOUT_NUMN")
    if daily_value is None and pay.get("dailyMinimumPayoutAtomic") and (flag=="false" or pay.get("dailyPayoutEnabled")):
        daily_value = format(Decimal(pay["dailyMinimumPayoutAtomic"])/10**18, "f")
    if flag == "true" and not daily_value:
        raise ValueError("Set DAILY_MINIMUM_PAYOUT_NUMN when enabling daily payouts")
    pay["dailyPayoutEnabled"] = flag == "true"
    if daily_value is not None:
        pay["dailyMinimumPayoutAtomic"] = daily_minimum(daily_value, values["MINIMUM_PAYOUT_NUMN"] if flag=="true" else "172800")
    minimum = Decimal(values["MINIMUM_PAYOUT_NUMN"]) * 10**18
    interval = int(values["PAYOUT_INTERVAL_MINUTES"])
    solo = Decimal(values["SOLO_FEE_PERCENT"]) * 100
    if (
        not minimum.is_finite()
        or not 0 < minimum < 2**128
        or minimum != minimum.to_integral_value()
    ):
        raise ValueError("Invalid minimum payout")
    if interval != 10:
        raise ValueError("POOL payout interval is fixed at 10 minutes")
    if (
        not solo.is_finite()
        or not 0 <= solo <= 10000
        or solo != solo.to_integral_value()
    ):
        raise ValueError("Invalid SOLO fee")
    logo = values["POOL_LOGO"].strip()
    if logo:
        path = Path(logo).expanduser().resolve()
        if not path.is_file() or path.stat().st_size > 2 * 1024 * 1024:
            raise ValueError("Logo must be a PNG file, maximum 2 MiB")
        import struct

        with path.open("rb") as f:
            header = f.read(24)
        if (
            len(header) != 24
            or header[:8] != b"\x89PNG\r\n\x1a\n"
            or header[12:16] != b"IHDR"
        ):
            raise ValueError("Logo must be PNG")
        w, h = struct.unpack(">II", header[16:24])
        if not 1 <= w <= 1024 or not 1 <= h <= 1024:
            raise ValueError("Logo dimensions must be at most 1024 x 1024")
        folder = ROOT / "branding"
        folder.mkdir(mode=0o700, exist_ok=True)
        write_private_bytes(folder / "logo.png", path.read_bytes())
    host = values["POOL_PUBLIC_HOST"].strip()
    if host and not re.fullmatch(r"[A-Za-z0-9.-]{1,253}", host):
        raise ValueError("Public host must be a DNS name or IPv4 address without scheme or port")
    base["api"].pop("admin", None)
    base["api"]["publicHost"] = host
    base["disablePayment"] = True
    base["api"]["poolName"] = values["POOL_NAME"].strip()
    base["api"]["poolLogo"] = str(ROOT / "branding/logo.png") if logo else ""
    base["poolAddress"]["address"] = values["POOL_WALLET_ADDRESS"]
    accounting = base["numen"]["accounting"]
    if accounting.get("mode") == "pplns":
        accounting["mode"] = "pool"
    if "pplnsMultiplier" in accounting:
        accounting.setdefault("poolMultiplier", accounting.pop("pplnsMultiplier"))
    for port in base["ports"].values():
        if port.get("rewardMode") == "pplns":
            port["rewardMode"] = "pool"
    base["numen"]["accounting"]["feeBps"] = int(fee)
    base["numen"]["nodeRpc"] = values["NODE_RPC_URL"]
    base["numen"]["journal"] = values["JOURNAL_PATH"]
    base["numen"]["verifier"] = str(ROOT / "bin/numen-poscan-verifier")
    base["numen"]["accounting"]["soloFeeBps"] = int(solo)
    base["numen"]["accounting"]["minimumPayoutAtomic"] = str(int(minimum))
    base["numen"]["payouts"].update(
        enabled=values.get("AUTO_PAYOUT_ENABLED","true")=="true",
        confirmGenesis=base["numen"]["genesisHash"],
        signerSocket=str(ROOT / "secrets/signer.sock"),
        intervalSeconds=interval * 60,
    )
    daily = Decimal(values["DAILY_SIGN_LIMIT_NUMN"]) * 10**18
    if (
        not daily.is_finite()
        or not 0 <= daily <= 172800 * 10**18
        or (daily != 0 and daily < minimum)
        or daily != daily.to_integral_value()
    ):
        raise ValueError("Invalid daily signing limit")
    base["numen"]["payouts"]["dailySignAtomic"] = str(int(daily))
    if "MINER_MINIMUMS_JSON" in values:
        mm=json.loads(values["MINER_MINIMUMS_JSON"])
        if not isinstance(mm,dict) or len(mm)>50000:raise ValueError("Invalid miner minimum overrides")
        for addr,v in mm.items():
            if not address_valid(addr) or not isinstance(v,str) or not re.fullmatch(r"0|[1-9][0-9]*",v) or not minimum<=Decimal(v)<=Decimal(base["numen"]["payouts"]["maxBatchAtomic"]):raise ValueError("Invalid miner minimum override")
        base["numen"]["accounting"]["minerMinimums"]=mm
    if minimum > Decimal(base["numen"]["payouts"]["maxBatchAtomic"]):
        raise ValueError("Minimum exceeds maximum batch amount")
    return base


def main():
    p = argparse.ArgumentParser()
    p.add_argument("mode", choices=["setup", "apply", "export", "repair-rpc", "daily-preview"])
    p.add_argument("--base", type=Path)
    p.add_argument("--rpc-url")
    a = p.parse_args()
    os.umask(0o077)
    base = json.loads(
        (
            a.base
            or (CONFIG if CONFIG.exists() else ROOT / "config.numen.example.json")
        ).read_text()
    )
    if a.mode == "daily-preview":
        values = {"MINIMUM_PAYOUT_NUMN":format(Decimal(base["numen"]["accounting"]["minimumPayoutAtomic"])/10**18,"f")}
        print("Preview only. No configuration will be saved and no funds will be sent.")
        ask_daily(values)
        print("DAILY_PAYOUT_ENABLED="+json.dumps(values["DAILY_PAYOUT_ENABLED"]))
        if values["DAILY_PAYOUT_ENABLED"]=="true":
            print("DAILY_MINIMUM_PAYOUT_NUMN="+json.dumps(values["DAILY_MINIMUM_PAYOUT_NUMN"]))
        return
    if a.mode == "repair-rpc":
        if a.base or not CONFIG.is_file() or CONFIG.is_symlink():
            raise ValueError("Repair requires the existing local configuration")
        if Path(str(CONFIG) + ".pending").exists():
            raise ValueError("Pending settings exist; resolve them before repairing RPC")
        import fcntl, subprocess, sys
        from rpc_preflight import plan
        with (ROOT / ".startup.lock").open("a") as lock:
            try:
                fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError as exc:
                raise ValueError("Stop the pool before repairing RPC") from exc
            # Older launchers may not hold the lock.
            for entry in Path("/proc").iterdir():
                if not entry.name.isdigit():
                    continue
                try:
                    exe = (entry / "exe").readlink().name.removesuffix(" (deleted)")
                except OSError:
                    continue
                if exe in ("numen-pool", "numen-payout-signer"):
                    raise ValueError("Stop pool and signer before repairing RPC")
            base = json.loads(CONFIG.read_text())
            value = a.rpc_url or input("Node HTTP RPC [http://127.0.0.1:9944]: ").strip() or "http://127.0.0.1:9944"
            validate_field("NODE_RPC_URL", value, {}, base)
            base["numen"]["nodeRpc"] = value
            plan(base)
            write_private(CONFIG, json.dumps(base, indent=2) + "\n")
            subprocess.run([sys.executable, __file__, "export"], check=True)
        print("RPC repaired; wallet, journal, accounting and Redis settings preserved.")
        return
    if a.mode == "export":
        n=base["numen"]; ac=n["accounting"]; pay=n["payouts"]; api=base["api"]
        def numn(v): return format(Decimal(v)/10**18,"f")
        vals=dict(zip(KEYS,[api.get("poolName","Numen Pool"),base["poolAddress"]["address"],str(Decimal(ac["feeBps"])/100),n["nodeRpc"],n["journal"],numn(ac["minimumPayoutAtomic"]),"10",str(Decimal(ac.get("soloFeeBps",ac["feeBps"]))/100),api.get("poolLogo",""),numn(pay.get("dailySignAtomic","172800000000000000000000")),api.get("publicHost","")]))
        vals.update(dict(zip(EXTRA_KEYS,["true" if pay["enabled"] else "false",numn(pay["maxBatchAtomic"]),str(pay["maxBatchRecipients"]),numn(pay["maxFeeAtomic"]),numn(pay["reserveAtomic"]),str(ac["poolMultiplier"]),json.dumps(ac.get("minerMinimums") or {},separators=(",",":"))])))
        vals["DAILY_PAYOUT_ENABLED"]="true" if pay.get("dailyPayoutEnabled") else "false"
        vals["DAILY_MINIMUM_PAYOUT_NUMN"]=numn(pay.get("dailyMinimumPayoutAtomic") or "100000000000000000")
        write_private(ENV,"".join(k+"="+json.dumps(v,ensure_ascii=False)+"\n" for k,v in vals.items()))
        print("Private .env synchronized from active configuration.")
        return
    if Path(str(CONFIG)+".pending").exists():
        raise ValueError("Settings pending; review offline before editing .env")
    if a.mode == "setup":
        if ENV.exists():
            raise ValueError(".env already exists; edit it and use apply")
        defaults = [
            "Numen Pool",
            base["poolAddress"]["address"],
            str(Decimal(base["numen"]["accounting"]["feeBps"]) / 100),
            base["numen"]["nodeRpc"],
            str(ROOT / "data/shares.jsonl") if not CONFIG.exists() else base["numen"]["journal"],
            "1",
            "10",
            "1",
            "",
            "172800",
            "",
        ]
        print("Numen Pool | Setup wizard")
        print("Press Enter to accept the value in brackets. Invalid answers are requested again.")
        print("Use Ctrl+C to cancel. Never enter a recovery phrase or private key in these settings.")
        values = dict(zip(KEYS, defaults))
        fields = [
            ("POOL_NAME", "Pool name", "Choose the name miners will see on your pool website. Example: PoolNumen."),
            ("POOL_PUBLIC_HOST", "Public hostname or IPv4", "Use your server IP or domain, e.g. pool.example.com. For local testing use 127.0.0.1. No http:// or port. Blank uses browser hostname; this does not open network ports."),
            ("POOL_LOGO", "Optional PNG logo path", "Blank uses the built-in logo. Maximum 2 MiB and 1024 x 1024."),
            ("NODE_RPC_URL", "Node HTTP RPC", "Same-server Numen node: http://127.0.0.1:9944. Keep this default for Linux or WSL. Setup checks the real node and automatically uses a private Windows relay when needed."),
            ("POOL_WALLET_ADDRESS", "Reward wallet (public SS58 address)", "Public Numen address receiving block rewards. Never enter a private key here."),
            ("POOL_FEE_PERCENT", "POOL fee (%)", "Percentage kept by the pool operator for shared mining. Example: 1 means 1%."),
            ("SOLO_FEE_PERCENT", "SOLO fee (%)", "Percentage kept by the operator when a solo miner finds a block. Example: 1 means 1%."),
            ("MINIMUM_PAYOUT_NUMN", "POOL minimum payout (NUMN)", "POOL-only threshold. SOLO has no minimum and waits 10 minutes after block discovery and verified finality."),
            ("DAILY_SIGN_LIMIT_NUMN", "Daily signing limit (NUMN)", "Maximum amount the signer may approve per UTC day (0–172800 NUMN). 0 disables this safety limit. Failed broadcasts also count."),
            ("JOURNAL_PATH", "Share journal path", "File storing mining and accounting records. Press Enter for a new installation; preserve the existing file when upgrading."),
        ]
        for i, (key, label, help_text) in enumerate(fields, 1):
            print(f"\n[{i}/{len(fields)}] {help_text}")
            while True:
                default = values[key]
                value = input(f"{label} [{default}]: ").strip() or default
                try:
                    validate_field(key, value, values, base)
                except (ValueError, ArithmeticError, OSError) as exc:
                    print(f"Invalid input: {exc}. Please try again.")
                    continue
                values[key] = value
                break
        ask_daily(values)
        print("\nReview your settings (no secrets):")
        print("  Daily POOL payout at 00:00 UTC: " + (values["DAILY_MINIMUM_PAYOUT_NUMN"] + " NUMN minimum" if values["DAILY_PAYOUT_ENABLED"]=="true" else "Disabled"))
        print("  POOL payment cycle: 10 minutes from startup; SOLO: 10 minutes after each block is found.")
        for key, label, _ in fields:
            print(f"  {label}: {values[key] or '(default)'}")
        while True:
            answer = input("Save these settings? [Y/n]: ").strip().lower()
            if answer in ("", "y", "yes"):
                break
            if answer in ("n", "no"):
                print("Cancelled. No settings saved. Run setup again to change answers.")
                return 1
            print("Enter Y or N.")
    else:
        values = read_env(ENV)
    old_enabled=base["numen"]["payouts"].get("enabled",False)
    old_accounting=dict(base["numen"]["accounting"])
    if a.mode=="apply" and CONFIG.exists():
        if values["JOURNAL_PATH"]!=base["numen"]["journal"] or values["POOL_WALLET_ADDRESS"]!=base["poolAddress"]["address"]:
            raise ValueError("Journal relocation and wallet identity require offline maintenance")
    config = render(values, base)
    if a.mode=="apply" and CONFIG.exists():
        if "AUTO_PAYOUT_ENABLED" not in values:config["numen"]["payouts"]["enabled"]=old_enabled
        ac=config["numen"]["accounting"]
        if any(ac.get(k)!=old_accounting.get(k) for k in ("feeBps","soloFeeBps","poolMultiplier")):ac["versionedFees"]=True
    Path(config["numen"]["journal"]).parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    if a.mode == "setup":
        write_private(
            ENV,
            "".join(
                k + "=" + json.dumps(v, ensure_ascii=False) + "\n"
                for k, v in values.items()
            ),
        )
    write_private(CONFIG, json.dumps(config, indent=2) + "\n")
    print(
        "Private configuration saved. Automatic payouts configured; signer required. Branding saved; restart pool to apply."
    )


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (ValueError, OSError, ArithmeticError, KeyError) as e:
        raise SystemExit("Configuration failed: " + str(e))
