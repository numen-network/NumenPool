#!/usr/bin/env python3
"""Add dedicated TLS ports without modifying existing TCP ports."""
import argparse, copy, json, os, ssl, tempfile
from pathlib import Path
p=argparse.ArgumentParser(description=__doc__)
p.add_argument('--config',type=Path,default=Path(__file__).resolve().parent.parent/'config.numen.json')
p.add_argument('--cert',type=Path,required=True); p.add_argument('--key',type=Path,required=True)
p.add_argument('--pool-source',type=int,default=3032); p.add_argument('--solo-source',type=int,default=3033)
p.add_argument('--pool-port',type=int,default=3332); p.add_argument('--solo-port',type=int,default=3333)
a=p.parse_args()
try:
    if a.config.is_symlink(): raise ValueError('Config must not be a symlink')
    cert,key=a.cert.absolute(),a.key.absolute()
    ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); ctx.load_cert_chain(str(cert),str(key))
    c=json.loads(a.config.read_text()); ports=c['ports']
    if c.get('engine')!='numen': raise ValueError('Expected Numen configuration')
    if len({a.pool_source,a.solo_source,a.pool_port,a.solo_port})!=4: raise ValueError('Ports must be distinct')
    for src,dst,mode in [(a.pool_source,a.pool_port,'pool'),(a.solo_source,a.solo_port,'solo')]:
        if not 1024<=dst<=65535 or dst==c.get('api',{}).get('port'): raise ValueError('Invalid TLS port')
        original=ports[str(src)]
        if original.get('rewardMode')!=mode or original.get('tls'): raise ValueError('Expected plaintext '+mode+' source')
        new=copy.deepcopy(original); new['tls']={'certFile':str(cert),'keyFile':str(key)}
        if str(dst) in ports and ports[str(dst)]!=new: raise ValueError('Destination port already configured: '+str(dst))
        ports[str(dst)]=new
    fd,tmp=tempfile.mkstemp(dir=a.config.parent,prefix='.private-')
    try:
        st=a.config.stat()
        with os.fdopen(fd,'w') as f:
            if os.geteuid()==0: os.fchown(f.fileno(),st.st_uid,st.st_gid)
            json.dump(c,f,indent=2); f.write('\n'); f.flush(); os.fsync(f.fileno())
        os.replace(tmp,a.config)
    finally:
        if os.path.exists(tmp): os.unlink(tmp)
    print('TLS configured. Restart pool or send SIGHUP to actual pool process. Listen host:',c['numen'].get('listenHost'))
except (OSError,ValueError,KeyError) as e: raise SystemExit(str(e))
