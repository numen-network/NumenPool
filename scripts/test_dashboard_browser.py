"""Optional headless browser smoke test (pip install playwright; Chromium required).
Uses simulated API responses only; no miner or mainnet transactions."""
import json, threading, time, os
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from pathlib import Path
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright

ROOT=Path(__file__).resolve().parent.parent
STATE={"block":None,"pending":False}
i={"rpc":"http://127.0.0.1:9944","wallet":"nu2eF74vPT2U7r2zB193g9SCsZJ7xFToFUtqso9rgsfhyLz6h","journal":"/tmp/shares.jsonl","logo":"","poolFeeBps":100,"soloFeeBps":100,"minimumAtomic":"1000000000000000000","intervalSeconds":600,"dailyAtomic":"172800000000000000000000","enabled":True,"maxBatchAtomic":"100000000000000000000","maxBatchRecipients":16,"reserveAtomic":"5000000000000000000","maxFeeAtomic":"1000000000000000000","poolMultiplier":2}
settings={"branding":{"name":"Numen Pool","host":""},"installation":i,"ports":{},"connectionTimeout":120,"api":{}}
class Handler(SimpleHTTPRequestHandler):
    def log_message(self,*args): pass
    def reply(self,data):
        self.send_response(200);self.send_header("Content-Type","application/json");self.end_headers();self.wfile.write(json.dumps(data).encode())
    def do_GET(self):
        p=urlsplit(self.path).path
        if p=="/api/live/events":
            self.send_response(200);self.send_header("Content-Type","text/event-stream");self.end_headers()
            try:
                while True:
                    now=int(time.time()*1000)
                    shares=[{"at":now-j*180,"mode":m,"quality":12+(j*17)%86} for j in range(160) for m in ("pool","solo")]
                    self.wfile.write(("data: "+json.dumps({"now":now,"shares":shares,"seconds":[{"at":now//1000,"mode":"pool","accepted":5,"rejected":0,"stale":0,"unavailable":0}]})+"\n\n").encode());self.wfile.flush();time.sleep(1)
            except (BrokenPipeError,ConnectionResetError):pass
        elif p=="/api/blocks":self.reply({"candidates":int(bool(STATE["block"])),"blocks":[STATE["block"]] if STATE["block"] else [],"status":"available","chainReady":True})
        elif p=="/api/pool" or p=="/admin-api/pool":self.reply({"hashrate5min":333000,"hashrateUnit":"H/s","shareStats10min":{"accepted":7},"network":{}})
        elif p.endswith("/history"):self.reply({"points":[],"hashrateUnit":"H/s"})
        elif p.endswith("/accounting"):self.reply({"rewardAtomic":"16000000000000000000","accountedBlocks":1})
        elif p=="/api/recent-payouts":self.reply({"rows":[{"height":897427,"recipient":"nuabcde…12345","amountAtomic":"15840000000000000000","txHash":"0x"+"a"*64}],"hasNext":False})
        elif p=="/api/branding":self.reply({"name":"Numen Pool","logo":"/dashboard/numen-logo.svg"})
        elif p=="/api/config/ports":self.reply({})
        elif p=="/admin-api/auth/session":self.reply({"csrfToken":"fixture"})
        elif p=="/admin-api/settings":self.reply({"version":"v1","settings":settings,"pending":STATE["pending"],"inForce":not STATE["pending"]})
        elif p.startswith("/admin-api/"):self.reply({})
        else:
            self.path={"/dashboard/":"/index.html","/admin/":"/admin.html","/admin/app.js":"/admin.js"}.get(p,p.removeprefix("/dashboard"))
            super().do_GET()
    def do_PUT(self):
        assert self.path=="/admin-api/settings"
        d=json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        assert d["settings"]["installation"]["poolFeeBps"]==100
        assert d["settings"]["installation"]["dailyAtomic"]=="172800000000000000000000"
        assert d["settings"]["installation"]["minimumAtomic"]=="1750000000000000000"
        settings.update(d["settings"]);STATE["pending"]=True;self.reply({"ok":True,"restartRequired":True})

def main():
    os.chdir(ROOT/"api/dashboard")
    server=ThreadingHTTPServer(("127.0.0.1",0),Handler)
    threading.Thread(target=server.serve_forever,daemon=True).start()
    base="http://127.0.0.1:"+str(server.server_port)
    with sync_playwright() as p:
        browser=p.chromium.launch(executable_path=os.environ.get("CHROMIUM","/usr/bin/chromium"),headless=True,args=["--no-sandbox"])
        page=browser.new_page(viewport={"width":1280,"height":950})
        errors=[];page.on("pageerror",lambda e:errors.append(str(e)))
        page.goto(base+"/dashboard/",wait_until="domcontentloaded")
        page.wait_for_function("typeof lastSnapshot !== 'undefined' && lastSnapshot !== null")
        page.wait_for_function("document.querySelector('#live-state').textContent==='Live'")
        STATE["block"]={"id":"abcdef0123456","height":897427,"foundAt":int(time.time()),"rewardMode":"pool","status":"canonical","submission":"imported"}
        page.wait_for_function("effects.get('abcdef0123456')?.kind==='found'",timeout=15000)
        page.wait_for_timeout(1700)
        assert page.locator("#payout-rows").inner_text().find("15.84 NUMN")>=0
        assert page.locator("#calc-hash").count()==0
        if os.environ.get("SCREENSHOT"):page.locator("#genesis").screenshot(path=os.environ["SCREENSHOT"])
        STATE["block"]={**STATE["block"],"status":"finalized","rewardAtomic":"16000000000000000000"}
        page.wait_for_function("effects.get('abcdef0123456')?.kind==='finalized'",timeout=15000)
        page.wait_for_timeout(1000)
        page.locator('[data-live="shares"]').click()
        page.wait_for_selector("#share-log-rows table")
        page.locator("#live-close").click()
        page.set_viewport_size({"width":390,"height":844})
        page.wait_for_timeout(300)
        assert page.locator("#genesis").evaluate("c=>c.clientHeight")>=600
        page.goto(base+"/admin/",wait_until="domcontentloaded")
        page.locator('[data-page="settings-page"]').click()
        assert page.locator("#install-poolFeeBps").is_disabled()
        assert page.locator("#install-wallet").is_disabled()
        page.locator("#install-minimumAtomic").fill("1.75")
        page.on("dialog",lambda d:d.accept())
        page.locator("#settings-save").click()
        page.wait_for_function("document.querySelector('#settings-active').textContent.includes('pending restart')")
        assert not errors,errors
        browser.close()
    server.shutdown()
    print("PASS: live SSE, block animation, finality, mobile chart, admin exact-decimal draft")
if __name__=="__main__":main()
