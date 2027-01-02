#!/usr/bin/env bash
# WSL launcher. The packaged .sh has an embedded source archive below.
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
umask 077
host=${1:-}
if [[ ! $host =~ ^[a-zA-Z0-9_][a-zA-Z0-9_.-]*(@[a-zA-Z0-9_.-]+)?$ ]]; then
    echo "Usage: bash $0 user@server" >&2
    exit 2
fi
d=$(mktemp -d)
trap 'rm -rf -- "$d"' EXIT
if grep -qx '__NUMEN_PAYLOAD__' "$0"; then
    sed '1,/^__NUMEN_PAYLOAD__$/d' "$0" | base64 -d > "$d/source.zip"
else
    echo "Use the standalone NumenPool-2.0.0-server-test.sh package." >&2
    exit 1
fi
python3 - "$host" "$d/source.zip" <<'PY'
import hashlib, pathlib, shlex, subprocess, sys
data = pathlib.Path(sys.argv[2]).read_bytes()
remote = """
import hashlib, os, pathlib, select, signal, subprocess, sys, tempfile, time, zipfile
with tempfile.TemporaryDirectory(prefix='numen200.') as tmp:
    raw = sys.stdin.buffer.read(int(sys.argv[1]))
    if hashlib.sha256(raw).hexdigest() != sys.argv[2]:
        raise SystemExit('Transfer checksum mismatch')
    print('Source SHA256 OK', flush=True)
    archive = pathlib.Path(tmp) / 'source.zip'
    archive.write_bytes(raw)
    with zipfile.ZipFile(archive) as z:
        z.extractall(tmp)
    root = pathlib.Path(tmp) / 'NumenPool-v2.0.0'
    os.environ['PATH'] = '/usr/local/go/bin:' + str(pathlib.Path.home()/'go/bin') + ':' + os.environ['PATH']
    os.environ.update(LC_ALL='C.UTF-8', LANG='C.UTF-8', LANGUAGE='en')
    child = subprocess.Popen([sys.executable, '-u', 'scripts/server-test.py'], cwd=root, stdin=subprocess.DEVNULL, start_new_session=True)
    deadline = time.monotonic() + 7200
    try:
        while child.poll() is None and time.monotonic() < deadline:
            if select.select([sys.stdin], [], [], 1)[0]:
                break
    finally:
        if child.poll() is None:
            os.killpg(child.pid, signal.SIGTERM)
            try:
                child.wait(5)
            except subprocess.TimeoutExpired:
                os.killpg(child.pid, signal.SIGKILL)
                child.wait()
    sys.exit(child.returncode)
"""
cmd = 'python3 -c ' + shlex.quote(remote) + ' ' + str(len(data)) + ' ' + hashlib.sha256(data).hexdigest()
print('SSH:', sys.argv[1], '| Live read-only test | Ctrl+C', flush=True)
proc = subprocess.Popen(['ssh','-T','-o','ExitOnForwardFailure=yes','-o','ServerAliveInterval=15',
                         '-o','ServerAliveCountMax=3','-L','127.0.0.1:20805:127.0.0.1:20805',
                         sys.argv[1],cmd], stdin=subprocess.PIPE, start_new_session=False)
try:
    proc.stdin.write(data)
    proc.stdin.flush()
    sys.exit(proc.wait())
except KeyboardInterrupt:
    print('Stopping the test.')
except BrokenPipeError:
    sys.exit('SSH connection closed.')
finally:
    try:
        proc.stdin.close()
    except BrokenPipeError:
        pass
    try:
        proc.wait(8)
    except subprocess.TimeoutExpired:
        proc.terminate()
        proc.wait()
PY
exit 0
