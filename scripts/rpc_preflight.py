"""Private Numen RPC discovery and bounded Windows/WSL loopback relay."""
import argparse
import http.client
import ipaddress
import json
from pathlib import Path
import socket
import subprocess
import sys
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parent.parent
MAINNET = "0x7b7c7b93a0454cf907b400703e67691394db8558bb07d470af3d0ac510d91904"
MAX_REQUEST = 4 * 1024 * 1024
MAX_RESPONSE = 32 * 1024 * 1024

class Unreachable(ValueError):
    pass

def endpoint(url):
    u = urlsplit(url)
    if (u.scheme != "http" or not u.hostname or u.username or u.password
            or u.query or u.fragment or u.port == 0):
        raise ValueError("Expected private HTTP RPC URL")
    if u.hostname != "localhost" and not ipaddress.ip_address(u.hostname).is_loopback:
        raise ValueError("RPC must remain on loopback; use a private local relay")
    return u.hostname, u.port or 80, u.path or "/"

def request(host, port, path, body, host_header=None):
    conn = http.client.HTTPConnection(host, port, timeout=10)
    try:
        headers = {"Content-Type": "application/json", "Connection": "close"}
        if host_header:
            headers["Host"] = host_header
        conn.request("POST", path, body, headers)
        response = conn.getresponse()
        data = response.read(MAX_RESPONSE + 1)
        if len(data) > MAX_RESPONSE:
            raise ValueError("RPC response too large")
        return response.status, data
    finally:
        conn.close()

def rpc(target, method, params, header=None):
    body = json.dumps({"jsonrpc": "2.0", "id": 1, "method": method, "params": params}).encode()
    try:
        status, data = request(*target, body, header)
    except (OSError, http.client.HTTPException) as exc:
        raise Unreachable(str(exc)) from exc
    if status != 200:
        raise ValueError(f"{method}: RPC HTTP {status}")
    result = json.loads(data)
    if not isinstance(result, dict) or result.get("id") != 1 or result.get("jsonrpc") != "2.0":
        raise ValueError("Unexpected JSON-RPC response")
    if "error" in result:
        raise ValueError(f"{method}: {result['error']}")
    if "result" not in result:
        raise ValueError(f"{method}: missing result")
    return result["result"]

def wsl():
    try:
        return "microsoft" in Path("/proc/sys/kernel/osrelease").read_text().lower()
    except OSError:
        return False

def gateway():
    result = subprocess.run(["ip", "-4", "route", "show", "default"], capture_output=True,
                            text=True, check=True, timeout=3)
    for line in result.stdout.splitlines():
        words = line.split()
        if words[:2] == ["default", "via"]:
            ip = ipaddress.IPv4Address(words[2])
            if any(ip in ipaddress.IPv4Network(net) for net in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16")):
                return str(ip)
    raise ValueError("No private Windows host gateway found")

def verify(config, target, header=None, check_task=True):
    expected = config["numen"]["genesisHash"]
    if expected != MAINNET:
        raise ValueError("Configured genesis is not Numen mainnet")
    if rpc(target, "chain_getBlockHash", [0], header) != expected:
        raise ValueError("Unexpected chain genesis; refusing to switch RPC endpoints")
    if check_task:
        health = rpc(target, "system_health", [], header)
        if not isinstance(health, dict) or health.get("isSyncing") is not False:
            raise ValueError("Node is still synchronizing or health is unavailable; wait for sync and retry")
        try:
            task = rpc(target, "mining_getTask", [], header)
        except ValueError as exc:
            raise ValueError("Node has no usable mining task. Start the node with --miner set to the pool reward wallet and retry. " + str(exc)) from exc
        if not isinstance(task, dict) or task.get("miner") != config["poolAddress"]["address"]:
            raise ValueError("Node mining wallet differs from the pool reward wallet. Restart the node with --miner " + config["poolAddress"]["address"])
        if task.get("protocol") != "poscan-v1":
            raise ValueError("Node mining protocol is not poscan-v1")

def plan(config, check_task=True):
    target = endpoint(config["numen"]["nodeRpc"])
    # Fallback only on an unavailable transport, never on a responding wrong chain.
    try:
        verify(config, target, check_task=False)
    except Unreachable as exc:
        if not wsl() or target[0] not in ("127.0.0.1", "localhost") or target[1] not in (9944, 19944) or target[2] != "/":
            raise ValueError(f"Cannot reach {config['numen']['nodeRpc']}: {exc}. Start the node and check the RPC port.") from exc
    else:
        if check_task:
            verify(config, target)
        return "direct", target, None
    # The local port must be unused. Do not displace an existing listener.
    with socket.socket() as s:
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            s.bind(("127.0.0.1", target[1]))
        except OSError as exc:
            raise ValueError("Local RPC port is occupied by an unresponsive service. Stop or repair that service, then retry.") from exc
    host = gateway()
    upstream = (host, 9944, "/")
    try:
        verify(config, upstream, "localhost:9944", check_task=check_task)
    except Unreachable as exc:
        raise ValueError(f"Windows node RPC not reachable at {host}:9944. Start the Windows node. If the node listens only on Windows localhost, run scripts/setup-wsl-rpc.ps1 in administrator PowerShell; then retry.") from exc
    return "bridge", target, upstream

class Server(ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = True
    request_queue_size = 32

    def __init__(self, address, upstream):
        self.upstream = upstream
        self.slots = threading.BoundedSemaphore(16)
        super().__init__(address, Handler)

    def forward(self, body):
        return request(*self.upstream, body, "localhost:9944")

    def process_request(self, request_socket, client_address):
        if not self.slots.acquire(blocking=False):
            self.shutdown_request(request_socket)
            return
        try:
            super().process_request(request_socket, client_address)
        except BaseException:
            self.slots.release()
            raise

    def process_request_thread(self, *args):
        try:
            super().process_request_thread(*args)
        finally:
            self.slots.release()

class Handler(BaseHTTPRequestHandler):
    def setup(self):
        self.request.settimeout(10)
        super().setup()

    def log_message(self, *_):
        pass

    def do_POST(self):
        if self.path != "/" or self.headers.get("Transfer-Encoding"):
            self.send_error(400)
            return
        try:
            length = int(self.headers.get("Content-Length", "-1"))
        except ValueError:
            length = -1
        if not 0 < length <= MAX_REQUEST:
            self.send_error(413)
            return
        try:
            body = self.rfile.read(length)
            if len(body) != length:
                self.send_error(400)
                return
            status, data = self.server.forward(body)
        except (OSError, ValueError, http.client.HTTPException):
            self.send_error(502, "Windows node RPC unavailable")
            return
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Connection", "close")
        self.end_headers()
        self.wfile.write(data)

def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("mode", choices=["plan", "serve", "check"])
    args = parser.parse_args()
    try:
        config = json.loads((ROOT / "config.numen.json").read_text())
        if args.mode == "check":
            verify(config, endpoint(config["numen"]["nodeRpc"]))
            print("Node RPC preflight: mainnet, synchronization and reward wallet verified.")
            return
        mode, target, upstream = plan(config)
        if args.mode == "plan":
            print(mode)
            print("Node RPC: " + ("Windows/WSL private relay available." if upstream else "direct connection verified."), file=sys.stderr)
            return
        if mode != "bridge":
            raise ValueError("RPC no longer needs a relay; retry startup")
        with Server(("127.0.0.1", target[1]), upstream) as server:
            print(f"Private WSL RPC relay listening on 127.0.0.1:{target[1]}", flush=True)
            server.serve_forever()
    except (ValueError, OSError, KeyError, subprocess.SubprocessError) as exc:
        sys.exit("Node RPC preflight failed: " + str(exc) + "\nIf you entered the wrong local RPC port, stop the pool and run: python3 scripts/private-config.py repair-rpc")

if __name__ == "__main__":
    main()
