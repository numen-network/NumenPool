#!/usr/bin/env python3
"""Certbot deploy hook: validate, publish a protected pair, reload pool only."""
import argparse, fcntl, grp, os, pathlib, shutil, ssl, subprocess, tempfile
p=argparse.ArgumentParser(description=__doc__)
p.add_argument('domain'); p.add_argument('lineage',type=pathlib.Path); p.add_argument('--initial',action='store_true')
a=p.parse_args()
if os.geteuid()!=0: raise SystemExit('Root required')
root=pathlib.Path('/etc/numen-pool/stratum-tls')
gid=grp.getgrnam('numen-pool').gr_gid
with open(root/'.lock','a') as lock:
    fcntl.flock(lock,fcntl.LOCK_EX)
    stage=pathlib.Path(tempfile.mkdtemp(prefix='generation-',dir=root))
    current=root/'current'; pending=root/'.next'
    published=False
    try:
        os.chown(stage,0,gid); stage.chmod(0o750)
        for name in ('fullchain.pem','privkey.pem'):
            dest=stage/name
            shutil.copyfile(a.lineage/name,dest); os.chown(dest,0,gid); dest.chmod(0o640)
        cert=stage/'fullchain.pem'; key=stage/'privkey.pem'
        ctx=ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); ctx.load_cert_chain(str(cert),str(key))
        subprocess.run(['openssl','x509','-in',str(cert),'-noout','-checkend','86400'],check=True)
        subprocess.run(['openssl','verify','-purpose','sslserver','-verify_hostname',a.domain,'-untrusted',str(cert),str(cert)],check=True)
        old=os.readlink(current) if current.is_symlink() else None
        pending.unlink(missing_ok=True); pending.symlink_to(stage.name); os.replace(pending,current); published=True
        if not a.initial and subprocess.run(['systemctl','is-active','--quiet','numen-pool.service']).returncode==0:
            # The service may have a shell wrapper and a separate signer. Signal only the pool executable.
            cg=subprocess.check_output(['systemctl','show','-p','ControlGroup','--value','numen-pool.service'],text=True).strip()
            if not cg.startswith('/') or cg=='/': raise RuntimeError('Invalid service cgroup')
            import signal
            procs=pathlib.Path('/sys/fs/cgroup'+cg+'/cgroup.procs')
            targets=[]
            for pid in procs.read_text().split():
                try:
                    if pathlib.Path(os.readlink('/proc/'+pid+'/exe')).name=='numen-pool': targets.append(int(pid))
                except FileNotFoundError: pass
            if len(targets)!=1: raise RuntimeError('Expected exactly one pool process; restart service manually')
            os.kill(targets[0],signal.SIGHUP)
        print('Validated certificate published; new handshakes use it after pool reload.')
        # Keep previous generation for rollback; remove older generations only.
        for path in root.glob('generation-*'):
            if path.name not in (stage.name,old) and path.is_dir() and not path.is_symlink(): shutil.rmtree(path)
    finally:
        if not published: shutil.rmtree(stage)
