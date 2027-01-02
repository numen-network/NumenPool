#!/usr/bin/env bash
set -euo pipefail
# Keep project and dependency-tool output in English without changing the system locale.
export LC_ALL=C.UTF-8 LANG=C.UTF-8 LANGUAGE=en
python3 - <<'PY'
import socket, resource, os
with socket.socket() as s:
    s.bind(('127.0.0.1',0)); s.listen(1); s.settimeout(3)
    with socket.create_connection(s.getsockname(), timeout=3) as c:
        a,_=s.accept()
        with a:
            a.settimeout(3); c.sendall(b'OK'); assert a.recv(2)==b'OK'
print('LOCAL TCP: PASS; fd limits:', resource.getrlimit(resource.RLIMIT_NOFILE), 'CPUs:', os.cpu_count())
PY
