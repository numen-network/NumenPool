#!/usr/bin/env python3
"""Read-only Redis preflight; never changes DB contents or configuration."""
import json
import socket
import sys
from pathlib import Path

try:
    config = json.loads((Path(__file__).resolve().parent.parent / "config.numen.json").read_text())
    storage = config.get("storage")
    if not storage:
        print("Redis: storage disabled.")
        sys.exit(0)
    if storage.get("tls") or storage.get("network", "tcp") != "tcp":
        print("Redis: custom transport; native pool client will validate it.")
        sys.exit(0)
    with socket.create_connection((storage["host"], storage["port"]), timeout=3) as connection:
        with connection.makefile("rb") as reader:
            def command(*parts):
                items = [str(p).encode() for p in parts]
                connection.sendall(("*%d\r\n" % len(items)).encode() + b"".join(
                    ("$%d\r\n" % len(p)).encode() + p + b"\r\n" for p in items))
                return reader.readline(1024)
            if storage.get("password") and command("AUTH", storage["password"]) != b"+OK\r\n":
                raise ValueError("Authentication rejected")
            if command("SELECT", storage.get("db", 0)) != b"+OK\r\n":
                raise ValueError("Configured Redis database unavailable")
            if command("PING") != b"+PONG\r\n":
                raise ValueError("PING rejected")
    print("Redis preflight: configured database available.")
except (OSError, ValueError, KeyError) as exc:
    sys.exit("Redis preflight failed: " + str(exc))
