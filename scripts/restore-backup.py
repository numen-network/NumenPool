#!/usr/bin/env python3
"""Verify and extract into an empty staging directory; never overwrite live state."""
import argparse, hashlib, pathlib, tarfile, os
p=argparse.ArgumentParser(); p.add_argument('archive',type=pathlib.Path); p.add_argument('destination',type=pathlib.Path); a=p.parse_args()
os.umask(0o077)
expected=pathlib.Path(str(a.archive)+'.sha256').read_text().split()[0]
with a.archive.open('rb') as f: actual=hashlib.file_digest(f,'sha256').hexdigest()
if actual!=expected: raise SystemExit('Checksum mismatch')
a.destination.mkdir(mode=0o700,parents=False,exist_ok=False)
with tarfile.open(a.archive,'r:gz') as t:
 for m in t.getmembers():
  path=pathlib.PurePosixPath(m.name)
  if path.is_absolute() or '..' in path.parts or not (m.isfile() or m.isdir()): raise SystemExit('Unsafe archive member')
 t.extractall(a.destination,filter='data')
print('Staged only. Stop pool and Redis before manual restore; reconcile pending payments against chain before restart.')
