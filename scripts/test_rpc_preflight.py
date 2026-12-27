import contextlib
import json
import socket
import threading
import tempfile
import shutil
import subprocess
import sys
from pathlib import Path
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest.mock import patch

import rpc_preflight as m

WALLET = "nu43yMMYs9qHTTy3DWhk5PMSL7Lhjpz8LQHX9amn23YsMfakW"

def config(port=9944):
    return {"numen": {"nodeRpc": f"http://127.0.0.1:{port}", "genesisHash": m.MAINNET},
            "poolAddress": {"address": WALLET}}

@contextlib.contextmanager
def mock_node(genesis=m.MAINNET, wallet=WALLET, syncing=False, require_host=False):
    seen = []
    class Node(BaseHTTPRequestHandler):
        def log_message(self, *_): pass
        def do_POST(self):
            data = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
            seen.append((data["method"], self.headers["Host"]))
            if require_host and self.headers["Host"] != "localhost:9944":
                self.send_error(403)
                return
            result = {"chain_getBlockHash": genesis, "system_health": {"isSyncing": syncing},
                      "mining_getTask": {"miner": wallet, "protocol": "poscan-v1"}}.get(data["method"])
            body = json.dumps({"jsonrpc": "2.0", "id": data["id"], "result": result}).encode()
            self.send_response(200)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
    with ThreadingHTTPServer(("127.0.0.1", 0), Node) as server:
        t = threading.Thread(target=server.serve_forever, daemon=True)
        t.start()
        try:
            yield server.server_port, seen
        finally:
            server.shutdown()
            t.join()

class RPCPreflight(unittest.TestCase):
    def test_direct(self):
        with mock_node() as (port, seen), patch.object(m, "gateway", side_effect=AssertionError):
            mode, _, upstream = m.plan(config(port))
            self.assertEqual(mode, "direct")
            self.assertIsNone(upstream)
            self.assertIn("mining_getTask", [x[0] for x in seen])

    def test_wrong_chain_no_fallback(self):
        with mock_node(genesis="wrong") as (port, _), patch.object(m, "gateway", side_effect=AssertionError):
            with self.assertRaisesRegex(ValueError, "Unexpected chain genesis"):
                m.plan(config(port))

    def test_wrong_wallet(self):
        with mock_node(wallet="different") as (port, _):
            with self.assertRaisesRegex(ValueError, "wallet differs"):
                m.plan(config(port))

    def test_sync(self):
        with mock_node(syncing=True) as (port, _):
            with self.assertRaisesRegex(ValueError, "synchronizing"):
                m.plan(config(port))

    def test_wsl_fallback(self):
        with patch.object(m, "wsl", return_value=True), patch.object(m, "gateway", return_value="172.29.0.1"), patch.object(m, "verify") as verify, patch.object(m.socket, "socket") as sock:
            verify.side_effect = [m.Unreachable("refused"), None]
            mode, local, upstream = m.plan(config())
            self.assertEqual((mode, local, upstream), ("bridge", ("127.0.0.1", 9944, "/"), ("172.29.0.1", 9944, "/")))
            verify.assert_called_with(config(), upstream, "localhost:9944", check_task=True)
            sock.return_value.__enter__.return_value.bind.assert_called_once_with(("127.0.0.1", 9944))

    def test_no_fallback_on_linux(self):
        with patch.object(m, "wsl", return_value=False), patch.object(m, "verify", side_effect=m.Unreachable("refused")), patch.object(m, "gateway", side_effect=AssertionError):
            with self.assertRaisesRegex(ValueError, "Start the node"):
                m.plan(config())

    def test_gateway_wrong_chain(self):
        with patch.object(m, "wsl", return_value=True), patch.object(m, "gateway", return_value="172.29.0.1"), patch.object(m, "verify", side_effect=[m.Unreachable("refused"), ValueError("Unexpected chain genesis")]), patch.object(m.socket, "socket"):
            with self.assertRaisesRegex(ValueError, "Unexpected chain genesis"):
                m.plan(config())

    def test_bridge_live_http_host_and_cleanup(self):
        with mock_node(require_host=True) as (port, seen):
            with m.Server(("127.0.0.1", 0), ("127.0.0.1", port, "/")) as server:
                relay_port = server.server_port
                t = threading.Thread(target=server.serve_forever, daemon=True)
                t.start()
                try:
                    m.verify(config(relay_port), ("127.0.0.1", relay_port, "/"))
                    self.assertTrue(all(host == "localhost:9944" for _, host in seen))
                    status, _ = m.request("127.0.0.1", relay_port, "/", b"")
                    self.assertEqual(status, 413)
                finally:
                    server.shutdown()
                    t.join()
            with self.assertRaises(OSError):
                socket.create_connection(("127.0.0.1", relay_port), timeout=1)

    def test_repair_preserves_accounting(self):
        with tempfile.TemporaryDirectory() as temp, mock_node() as (port, _):
            root = Path(temp)
            scripts = root / "scripts"
            scripts.mkdir()
            for name in ("private-config.py", "rpc_preflight.py"):
                shutil.copy(Path(__file__).with_name(name), scripts / name)
            cfg = json.loads((m.ROOT / "config.numen.example.json").read_text())
            cfg["poolAddress"]["address"] = WALLET
            cfg["storage"]["db"] = 1
            path = root / "config.numen.json"
            path.write_text(json.dumps(cfg))
            journal = root / "shares.jsonl"
            journal.write_bytes(b"existing accounting\n")
            cfg["numen"]["journal"] = str(journal)
            path.write_text(json.dumps(cfg))
            new_url = f"http://127.0.0.1:{port}"
            cmd = [sys.executable, str(scripts / "private-config.py"), "repair-rpc", "--rpc-url"]
            result = subprocess.run(cmd + [new_url], capture_output=True, text=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            cfg["numen"]["nodeRpc"] = new_url
            self.assertEqual(cfg, json.loads(path.read_text()))
            self.assertIn('NODE_RPC_URL="' + new_url + '"', (root / ".env").read_text())
            self.assertEqual(journal.read_bytes(), b"existing accounting\n")
            old = path.read_bytes()
            result = subprocess.run(cmd + ["http://8.8.8.8:9944"], capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertEqual(path.read_bytes(), old)

    def test_public_rpc_rejected(self):
        for url in ("http://0.0.0.0:9944", "http://172.29.0.1:9944", "http://user:secret@127.0.0.1:9944"):
            with self.assertRaises(ValueError):
                m.endpoint(url)

if __name__ == "__main__":
    unittest.main(verbosity=2)
