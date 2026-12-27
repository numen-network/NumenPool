#!/usr/bin/env python3
"""Offline journal backup. Stop pool and signer before running; Redis separate."""
import argparse, json, os, pathlib, tarfile, tempfile, hashlib
p=argparse.ArgumentParser(description=__doc__)
p.add_argument('config',type=pathlib.Path); p.add_argument('output',type=pathlib.Path)
p.add_argument('--offline-confirmed',action='store_true',required=True)
a=p.parse_args(); cfg=a.config.resolve(); c=json.loads(cfg.read_text()); j=pathlib.Path(c['numen']['journal'])
if not j.is_absolute(): raise SystemExit('Use an absolute journal path in config')
if not j.is_file(): raise SystemExit('Journal missing')
paths=[j]+[pathlib.Path(str(j)+s) for s in ('.blocks.jsonl','.evidence','.accounting')]
if a.output.exists(): raise SystemExit('Output already exists')
os.umask(0o077)
with tempfile.NamedTemporaryFile(dir=a.output.resolve().parent,delete=False) as f: tmp=pathlib.Path(f.name)
try:
 with tarfile.open(tmp,'w:gz') as t:
  t.add(cfg,arcname='config.numen.json')
  for x in paths:
   if x.exists(): t.add(x,arcname='journal/'+x.name)
 with tarfile.open(tmp,'r:gz') as t:
  for m in t:
   if m.isfile():
    with t.extractfile(m) as f:
     while f.read(1024*1024): pass
 os.link(tmp,a.output)
finally: tmp.unlink(missing_ok=True)
h=hashlib.sha256()
with a.output.open('rb') as f:
 for chunk in iter(lambda:f.read(1024*1024),b''): h.update(chunk)
print('SHA256',h.hexdigest())
print('Backup created; Redis and signer keys are NOT included.')
