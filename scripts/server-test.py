"""Read only the existing local pool API. Never start a second pool."""
import http.client
import json
import os
from pathlib import Path
import re
import runpy
import ssl
import subprocess
import threading
import time

ui = runpy.run_path(str(Path(__file__).with_name('live-dashboard.py')))
LOCAL = '127.0.0.1'
PORT = 20000


def listener():
    pid = subprocess.check_output(['systemctl', 'show', '-p', 'MainPID', '--value', 'numen-pool'], text=True).strip()
    sockets = subprocess.check_output(['ss', '-Hlnpt', 'sport = :20000'], text=True)
    if not pid.isdecimal() or pid == '0' or not any('127.0.0.1:20000' in line and f'pid={pid},' in line for line in sockets.splitlines()):
        raise SystemExit('127.0.0.1:20000 could not verify the pool process. Use a root session.')
    return pid


class PoolConnection(http.client.HTTPSConnection):
    def __init__(self, timeout):
        # Local TLS certificate can be self-signed. Pin it after verifying listener PID.
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        context.check_hostname = False
        context.verify_mode = ssl.CERT_NONE
        super().__init__(LOCAL, PORT, timeout=timeout, context=context)

    def connect(self):
        super().connect()
        if self.sock.getpeercert(binary_form=True) != pinned:
            self.close()
            raise OSError('Local certificate changed')


PROBE = './receipt-probe'
cache = {}
cache_lock = threading.Lock()


class Live(ui['Handler']):
    def enrich(self, path, data):
        if path != '/api/recent-payouts' and not path.startswith('/api/accounting/miner/'):
            return
        rows = data.get('rows') if path == '/api/recent-payouts' else data.get('payments')
        if not isinstance(rows, list) or not Path(PROBE).is_file():
            return
        with cache_lock:
            now = time.monotonic()
            missing = {}
            for row in rows[:10]:
                if not isinstance(row, dict) or row.get('paidAt'):
                    continue
                key = (row.get('height'), str(row.get('txHash')))
                if not isinstance(key[0], int) or key[0] <= 0:
                    continue
                value, expiry = cache.get(key, (0, 0))
                if expiry > now:
                    if value:
                        row['paidAt'] = value
                else:
                    missing.setdefault(key, []).append(row)
            if not missing:
                return
            page = [{k: items[0][k] for k in ('height','blockHash','txHash') if k in items[0]}
                    for items in missing.values()]
            try:
                proc = subprocess.run([PROBE, '-test.run=^TestLiveReceiptTimes$'],
                    env=dict(os.environ, NUMEN_READ_RECEIPTS='1', GOMAXPROCS='2'),
                    input=json.dumps(page), text=True, capture_output=True, timeout=4, check=True)
                values = json.loads(next(line[9:] for line in proc.stdout.splitlines() if line.startswith('RECEIPTS ')))
                if not isinstance(values,list) or len(values)!=len(page):
                    return
            except (OSError, subprocess.SubprocessError, StopIteration, ValueError):
                return
            for (key, items), value in zip(missing.items(), values):
                if type(value) is not int or value < 0:
                    continue
                if len(cache) >= 1024:
                    cache.pop(next(iter(cache)))
                cache[key] = (value, now + (3600 if value else 120))
                if value:
                    for row in items:
                        row['paidAt'] = value

    def upstream(self, timeout):
        return PoolConnection(timeout)


def read(path):
    conn = PoolConnection(6)
    try:
        conn.request('GET', '/api/' + path)
        response = conn.getresponse()
        if response.status != 200:
            raise ValueError(f'{path}: HTTP {response.status}')
        return json.loads(response.read(16777216))
    finally:
        conn.close()


def inspect():
    a = read('accounting')
    b = read('blocks')
    p = read('pool')
    print('LIVE', {k: a.get(k) for k in ('runtimeStatus','runtimeSpecVersion','payoutStatus','reviewBlocks',
          'finalizedPayments','pendingPaymentBatches','feeReviewEvents')}, flush=True)
    print('Chain', b.get('bestHeight'), 'Finalized', b.get('finalizedHeight'), 'H/s', p.get('hashrate5min'), flush=True)
    if not b.get('chainReady') or a.get('runtimeStatus') != 'ready' or a.get('reviewBlocks') != 0 or a.get('payoutStatus') != 'ready':
        print('WARNING: Check chain, reward or payout health.', flush=True)


def probe():
    # Never pass the config file or private values to the test process.
    address = json.loads(Path('/etc/numen-pool/config.numen.json').read_text())['poolAddress']['address']
    if not re.fullmatch(ui['ADDRESS'], address):
        raise ValueError('Invalid public wallet')
    env = dict(os.environ, NUMEN_TEST_PUBLIC_ADDRESS=address, GOMAXPROCS='2', GOWORK='off')
    command = ['nice','-n','15','go','test','-mod=readonly','-p=1','-tags=livepool','-c','-o',PROBE,'./engine/numen']
    subprocess.run(command, env=env, check=True, timeout=300)
    subprocess.run([PROBE,'-test.timeout=100s','-test.run=^TestLiveServerProbe$','-test.v'],env=env,check=True,timeout=110)


if __name__ == '__main__':
    try:
        pid = listener()
    except (OSError, subprocess.SubprocessError) as exc:
        raise SystemExit('Could not verify numen-pool or ss on the server. ' + str(exc))
    pinned = ssl.PEM_cert_to_DER_cert(ssl.get_server_certificate((LOCAL, PORT), timeout=5))
    if listener() != pid:
        raise SystemExit('Pool PID changed')
    with ui['ThreadingHTTPServer']((LOCAL, ui['PORT']), Live) as server:
        inspect()
        try:
            probe()
        except (ValueError, OSError, KeyError, subprocess.SubprocessError) as exc:
            print('WARNING: v2.0.0 live node test failed.', exc, flush=True)
        print('Dashboard ready:', ui['URL'], '| Read-only | Press Ctrl+C to stop', flush=True)
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass
