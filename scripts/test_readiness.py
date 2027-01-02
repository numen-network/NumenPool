import runpy
import sys
import os
import json
import threading
import unittest
from pathlib import Path
from http.server import BaseHTTPRequestHandler, HTTPServer

m = runpy.run_path(str(Path(__file__).with_name("wait-ready.py")))


class Tests(unittest.TestCase):
    def test_transient(self):
        ticks = [0]
        def pause(n):
            ticks[0] += n
        def check():
            if ticks[0] == 0:
                raise FileNotFoundError()
            return ticks[0] >= 3
        self.assertTrue(m["wait"](check, 6, pause, lambda: ticks[0]))
        self.assertEqual(ticks[0], 3)
        self.assertFalse(m["wait"](lambda: False, 2, pause, lambda: ticks[0]))

    def test_loopback(self):
        data = dict(runtimeStatus="ready", payoutStatus="checking", payoutCallReady=True,
                    reviewBlocks=0, pendingPaymentBatches=0)
        class Handler(BaseHTTPRequestHandler):
            def do_GET(self):
                self.send_response(200)
                self.end_headers()
                self.wfile.write(json.dumps(data).encode())
        with HTTPServer(("127.0.0.1", 0), Handler) as server:
            threading.Thread(target=server.serve_forever, daemon=True).start()
            try:
                def check(binary=sys.executable):
                    return m["probe"](os.getpid(), binary, server.server_port, False)
                self.assertFalse(check())
                data["payoutStatus"] = "ready"
                self.assertTrue(check())
                self.assertFalse(check(__file__))
                data["reviewBlocks"] = 1
                self.assertFalse(check())
            finally:
                server.shutdown()


if __name__ == "__main__":
    unittest.main()
