"""Local assets with a fixed, public, read-only HTTPS data source."""
import http.client
import json
import re
import shutil
import subprocess
import sys
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1] / 'api/dashboard'
HOST = 'pool.numen-network.org'
PORT = 20805
URL = f'http://127.0.0.1:{PORT}/dashboard/'
FILES = {'/dashboard/': ('index.html', 'text/html; charset=utf-8'),
         '/dashboard/app.js': ('app.js', 'application/javascript'),
         '/dashboard/style.css': ('style.css', 'text/css'),
         '/dashboard/numen-logo.svg': ('numen-logo.svg', 'image/svg+xml')}
ADDRESS = r'[1-9A-HJ-NP-Za-km-z]{40,64}'
API = re.compile(r'/api/(?:pool(?:/history)?|blocks|accounting|config/ports|branding|connected-miners|recent-payouts|live/events|accounting/miner/'
                 + ADDRESS + '|miner/' + ADDRESS + r'(?:/rig/[a-zA-Z0-9_.-]{1,128})?)')


class Handler(BaseHTTPRequestHandler):
    def enrich(self, path, data):
        pass

    def upstream(self, timeout):
        return http.client.HTTPSConnection(HOST, timeout=timeout)

    def log_message(self, *_):
        pass

    def headers_for(self, mime, size=None):
        self.send_response(200)
        self.send_header('Content-Type', mime)
        self.send_header('Cache-Control', 'no-store')
        self.send_header('X-Content-Type-Options', 'nosniff')
        self.send_header('Content-Security-Policy', "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
        if size is not None:
            self.send_header('Content-Length', str(size))
        self.end_headers()

    def do_GET(self):
        if self.headers.get('Host') != f'127.0.0.1:{self.server.server_port}' or self.headers.get('Sec-Fetch-Site') == 'cross-site' and self.path.startswith('/api/'):
            return self.send_error(403)
        if not self.path.startswith('/') or len(self.path) > 1024:
            return self.send_error(400)
        path = urlsplit(self.path).path
        if path in ('/', '/dashboard'):
            self.send_response(302)
            self.send_header('Location', '/dashboard/')
            self.end_headers()
            return
        if path in FILES:
            file, mime = FILES[path]
            data = (ROOT / file).read_bytes()
            if file == 'index.html':
                data = (data.decode().replace('NUMN · Proof of Scan', HOST + ' · Read-only')
                        .replace('<body ', f'<body data-pool-host="{HOST}" ')
                        .replace('<a href="/">All pools</a>', '').encode())
            self.headers_for(mime, len(data))
            self.wfile.write(data)
            return
        if not API.fullmatch(path) or path.endswith(('/.', '/..')):
            return self.send_error(404)
        stream = path == '/api/live/events'
        conn = self.upstream(45 if stream else 8)
        started = False
        try:
            mime = 'text/event-stream' if stream else 'application/json'
            conn.request('GET', self.path, headers={'Accept': mime, 'User-Agent': 'NumenPool/2.0.0'})
            r = conn.getresponse()
            if r.status != 200 or r.headers.get_content_type() != mime:
                raise ValueError(f'HTTP {r.status} ({r.headers.get_content_type()})')
            if stream:
                self.headers_for(mime)
                started = True
                while line := r.readline(65536):
                    self.wfile.write(line)
                    self.wfile.flush()
            else:
                data = r.read(16777217)
                if len(data) > 16777216:
                    raise ValueError('Response too large')
                decoded = json.loads(data)
                if isinstance(decoded,dict):
                    self.enrich(path,decoded)
                    data = json.dumps(decoded, separators=(',',':')).encode()
                self.headers_for(mime, len(data))
                started = True
                self.wfile.write(data)
        except (OSError, ValueError, http.client.HTTPException) as exc:
            if not started:
                print(HOST, str(exc), flush=True)
                self.send_error(502, 'Live pool API unavailable')
        finally:
            conn.close()


if __name__ == '__main__':
    with ThreadingHTTPServer(('127.0.0.1', PORT), Handler) as server:
        print(URL, ' | HTTPS GET only |', HOST, ' | Ctrl+C', flush=True)
        if '--edge' in sys.argv and shutil.which('cmd.exe'):
            subprocess.Popen(['cmd.exe', '/c', 'start', '', 'microsoft-edge:' + URL])
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass
