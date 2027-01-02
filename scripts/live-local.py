"""Run an isolated loopback pool with a real mainnet node and no signer."""
import fcntl
import http.client
import json
import os
from pathlib import Path
import re
import signal
import shutil
import socket
import subprocess
import threading
import time
from contextlib import ExitStack

import rpc_preflight as rpc

ROOT = rpc.ROOT
LOCAL = '127.0.0.1'


class WindowsLoopback(rpc.Server):
    """Relay through Windows interop without opening a LAN listener."""
    def forward(self, body):
        try:
            response = subprocess.run(
                [self.upstream, '--disable', '--noproxy', '*', '--silent', '--fail',
                 '--connect-timeout', '2', '--max-time', '8', '--max-filesize', str(rpc.MAX_RESPONSE),
                 '-H', 'Content-Type: application/json', '--data-binary', '@-',
                 'http://127.0.0.1:9944/'],
                input=body, stdout=subprocess.PIPE, timeout=9, check=True)
        except subprocess.SubprocessError as exc:
            raise OSError('Windows localhost RPC failed') from exc
        if len(response.stdout) > rpc.MAX_RESPONSE:
            raise ValueError('RPC response too large')
        return 200, response.stdout


def connect(config, stack):
    for port in (9944, 19944):
        target = (LOCAL, port, '/')
        try:
            rpc.verify(config, target, check_task=False)
            break
        except rpc.Unreachable:
            continue
    else:
        curl = Path('/mnt/c/Windows/System32/curl.exe')
        if not rpc.wsl() or not curl.is_file():
            raise ValueError('No local node on 127.0.0.1:9944 or 19944. Check the node RPC port.')
        print('Checking Windows localhost:9944 via WSL…', flush=True)
        srv = stack.enter_context(WindowsLoopback((LOCAL, 0), str(curl)))
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        stack.callback(srv.shutdown)
        target = (LOCAL, srv.server_port, '/')
        try:
            rpc.verify(config, target, check_task=False)
        except (rpc.Unreachable, ValueError) as exc:
            raise ValueError(f'Windows localhost:9944 check failed ({exc}). Check node RPC and WSL interop.') from exc
    config['numen']['nodeRpc'] = f'http://{LOCAL}:{target[1]}'
    while True:
        health = rpc.rpc(target, 'system_health', [])
        if not isinstance(health, dict) or not isinstance(health.get('isSyncing'), bool):
            raise ValueError('Invalid node health response')
        if not health['isSyncing']:
            break
        print('Node synchronizing. Checking again in 10 seconds. Ctrl+C to stop.', flush=True)
        time.sleep(10)
    for attempt in range(91):
        try:
            task = rpc.rpc(target, 'mining_getTask', [])
            break
        except ValueError as exc:
            if '9001' not in str(exc) or 'no mining task available' not in str(exc):
                raise
            if attempt == 90:
                raise ValueError('No task after 180 seconds. Check mining mode and --miner on the node.') from exc
            if attempt % 5 == 0:
                print('Waiting for a mining task. Check mining mode and the public --miner address…', flush=True)
            time.sleep(2)
    wallet = task.get('miner') if isinstance(task, dict) else None
    if not isinstance(wallet, str) or not re.fullmatch('[1-9A-HJ-NP-Za-km-z]{40,64}', wallet):
        raise ValueError('No mining task available. Check the --miner address.')
    config['poolAddress']['address'] = wallet
    if task.get("protocol") != "poscan-v1":
        raise ValueError('Unexpected PoScan protocol')
    rpc.verify(config, target, check_task=False)
    return wallet


def stop(child):
    if child.poll() is None:
        child.terminate()
        try:
            child.wait(10)
        except subprocess.TimeoutExpired:
            child.kill()
            child.wait()


def accounting():
    conn = http.client.HTTPConnection(LOCAL, 20000, timeout=2)
    try:
        conn.request('GET', '/api/accounting')
        response = conn.getresponse()
        if response.status != 200:
            raise ValueError('Accounting API unavailable')
        return json.loads(response.read())
    finally:
        conn.close()


def run(stack):
    os.umask(0o077)
    config = json.loads((ROOT / 'config.numen.example.json').read_text())
    wallet = connect(config, stack)
    print('Numen MAINNET · Block reward address', wallet)
    print('Verify the address. Valid blocks may be submitted to mainnet. Transfers are disabled.')
    if input('Type YES to start the local pool: ').strip() != 'YES':
        return
    state = Path.home() / '.local/state/numen-pool-local' / wallet
    state.mkdir(mode=0o700, parents=True, exist_ok=True)
    state.chmod(0o700)
    lock = stack.enter_context((state / 'pool.lock').open('a'))
    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    for port in (3032, 3033, 20000, 16379):
        with socket.socket() as s:
            s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            try:
                s.bind((LOCAL, port))
            except OSError as exc:
                raise ValueError(f'Port {port} is in use. Existing service left unchanged.') from exc
    config['disablePayment'] = True
    config['api'] = dict(host=LOCAL, port=20000, poolName='3DPool Local', allowedOrigins=[])
    config['storage'] = dict(network='tcp', host=LOCAL, port=16379)
    n = config['numen']
    n.update(listenHost=LOCAL, journal=str(state / 'shares.jsonl'),
             verifier=str(ROOT / 'bin/numen-poscan-verifier'), payouts={'enabled': False})
    n['accounting']['feeBps'] = 100
    path = state / 'local.json'
    path.write_text(json.dumps(config, indent=2))
    path.chmod(0o600)
    redis = subprocess.Popen(['redis-server', '--bind', LOCAL, '--port', '16379',
                              '--protected-mode', 'yes', '--dir', str(state),
                              '--appendonly', 'yes', '--daemonize', 'no'], start_new_session=True)
    stack.callback(stop, redis)
    for _ in range(100):
        if redis.poll() is not None:
            raise ValueError('Redis failed to start')
        info = subprocess.run(['redis-cli', '-h', LOCAL, '-p', '16379', 'INFO', 'server'],
                              capture_output=True, text=True, timeout=3)
        if f'process_id:{redis.pid}' in info.stdout.splitlines():
            break
        time.sleep(.1)
    else:
        raise ValueError('Could not verify the local Redis process')
    pool = subprocess.Popen([str(ROOT / 'bin/numen-pool'), '-c', str(path)], cwd=state,
                            start_new_session=True)
    stack.callback(stop, pool)
    for _ in range(120):
        if pool.poll() is not None or redis.poll() is not None:
            raise ValueError('Local pool failed to start')
        try:
            a = accounting()
        except (OSError, http.client.HTTPException):
            time.sleep(.5)
            continue
        if a.get('autoPaymentEnabled') is not False:
            raise ValueError('Could not confirm that payouts are disabled')
        if a.get('runtimeStatus') == 'ready':
            print('Runtime', a.get('runtimeSpecVersion'), '· Block', a.get('sampleHeight'),
                  '· Miner reward (atomic)', a.get('sampleRewardAtomic'))
            break
        time.sleep(.5)
    else:
        raise ValueError('Node reward check failed. Pool stopped.')
    print('http://127.0.0.1:20000/dashboard/ | POOL 127.0.0.1:3032 | SOLO 127.0.0.1:3033 | Ctrl+C', flush=True)
    if rpc.wsl() and shutil.which('explorer.exe'):
        try:
            subprocess.Popen(['explorer.exe', 'http://127.0.0.1:20000/dashboard/'])
        except OSError:
            pass
    while pool.poll() is None and redis.poll() is None:
        time.sleep(1)
    raise ValueError('The pool or Redis stopped.')


if __name__ == '__main__':
    signal.signal(signal.SIGTERM, signal.default_int_handler)
    try:
        with ExitStack() as stack:
            run(stack)
    except KeyboardInterrupt:
        pass
    except (ValueError, OSError, EOFError, subprocess.SubprocessError) as exc:
        raise SystemExit(str(exc))
