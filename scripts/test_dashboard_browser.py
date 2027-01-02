"""Optional headless browser smoke test (pip install playwright; Chromium required).
Uses simulated API responses only; no miner or mainnet transactions."""
import json, threading, time, os
from http.server import ThreadingHTTPServer, SimpleHTTPRequestHandler
from pathlib import Path
from urllib.parse import urlsplit
from playwright.sync_api import sync_playwright

ROOT=Path(__file__).resolve().parent.parent
STATE={"block":None}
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
        elif p=="/api/pool":self.reply({"hashrate5min":333000,"hashrateUnit":"H/s","shareStats10min":{"accepted":7},"network":{}})
        elif p.endswith("/history"):self.reply({"points":[{"time":int(time.time())-60*k,"hashrate":333000+k} for k in range(60,-1,-1)],"bucketSeconds":60,"updatedAt":int(time.time()),"hashrateUnit":"H/s"})
        elif p.endswith("/accounting"):self.reply({"runtimeSpecVersion":10400,"runtimeTransactionVersion":2,"runtimeStatus":"ready","payoutCallReady":True,"payoutSchemaStatus":"ready","payoutStatus":"ready","rewardAtomic":"20000000000000000000","accountedBlocks":1})
        elif p=="/api/recent-payouts":self.reply({"rows":[{"height":897427,"recipient":"nuabcdeAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA12345","amountAtomic":"19800000000000000000","txHash":"0x"+"a"*64}],"hasNext":False})
        elif p=="/api/branding":self.reply({"name":"Numen Pool","logo":"/dashboard/numen-logo.svg"})
        elif p=="/api/config/ports":self.reply({})
        else:
            self.path={"/dashboard/":"/index.html"}.get(p,p.removeprefix("/dashboard"))
            super().do_GET()
def main():
    os.chdir(ROOT/"api/dashboard")
    server=ThreadingHTTPServer(("127.0.0.1",0),Handler)
    threading.Thread(target=server.serve_forever,daemon=True).start()
    base="http://127.0.0.1:"+str(server.server_port)
    with sync_playwright() as p:
        browser=p.chromium.launch(executable_path=os.environ.get("CHROMIUM","/usr/bin/chromium"),headless=True,args=["--no-sandbox"])
        page=browser.new_page(viewport={"width":1280,"height":950})
        page.set_default_timeout(8000)
        errors=[];page.on("pageerror",lambda e:errors.append(str(e)))
        page.goto(base+"/dashboard/",wait_until="domcontentloaded")
        page.wait_for_function("typeof blockBaseline !== 'undefined' && blockBaseline")
        page.wait_for_function("document.querySelector('#history-live').textContent==='Live'")
        STATE["block"]={"id":"abcdef0123456","height":897427,"foundAt":int(time.time()),"rewardMode":"pool","status":"canonical","submission":"imported"}
        page.wait_for_function("effects.has('abcdef0123456')",timeout=15000)
        page.wait_for_timeout(1700)
        assert page.locator("#payout-rows").inner_text().find("19.8 NUMN")>=0
        assert page.locator("#calc-hash").count()==0
        if os.environ.get("SCREENSHOT"):page.locator("#chart").screenshot(path=os.environ["SCREENSHOT"])
        STATE["block"]={**STATE["block"],"status":"finalized","rewardAtomic":"20000000000000000000"}
        page.wait_for_function("document.querySelector('#block-rows').textContent.includes('20 NUMN')",timeout=15000)
        page.wait_for_timeout(1000)
        assert page.locator("#share-log-rows").count()==0
        page.set_viewport_size({"width":390,"height":844})
        page.wait_for_timeout(300)
        assert page.locator("#chart").evaluate("c=>c.clientHeight")>0
        for path in ("/admin/","/admin-api/settings","/admin-api/auth/session"):
            assert page.request.get(base+path).status==404
        assert not errors,errors
        browser.close()
    server.shutdown()
    print("PASS: live SSE, block animation, finality, mobile chart, retired management routes")
if __name__=="__main__":main()
