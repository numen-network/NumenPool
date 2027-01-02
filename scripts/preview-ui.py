#!/usr/bin/env python3
"""Loopback-only, read-only UI preview; synthetic data, no node, wallet or Redis."""
import json
import sys
import time
import math
from http.server import ThreadingHTTPServer, BaseHTTPRequestHandler
from pathlib import Path
from urllib.parse import urlsplit, parse_qs

ASSETS = Path(__file__).resolve().parent.parent / "api/dashboard"
DIRECTORY = ASSETS.parent / "directory"
DIRECTORY_ASSETS = {
    "/": ("index.html", "text/html; charset=utf-8"),
    "/directory/style.css": ("style.css", "text/css; charset=utf-8"),
    "/directory/app.js": ("app.js", "text/javascript; charset=utf-8"),
}
DIRECTORY_ASSETS.update({
    "/directory/logos/" + name: ("logos/" + name, "image/webp" if name.endswith(".webp") else "image/svg+xml")
    for name in ("nitopool.webp", "ninjaraider.webp", "axehub.webp", "rplant.webp", "diffpool.svg", "pouncepool.svg")
})
WALLET = "nuDemoMinerAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA12345"
HASH = "0x" + "ab" * 32
START = time.time()
A = {"rewardAtomic":"20000000000000000000","allocatedAtomic":"19800000000000000000",
     "feeAtomic":"200000000000000000","poolFeeAtomic":"200000000000000000","soloFeeAtomic":"0",
     "unclassifiedFeeAtomic":"0","payoutActualFeeAtomic":"4319825290000000","payoutFeeKnownBatches":1,
     "payoutFeeMissingBatches":0,"accountedBlocks":1,"paidAtomic":"19800000000000000000",
     "outstandingAtomic":"0","pendingPaymentAtomic":"0","minimumPayoutAtomic":"1000000000000000000",
     "runtimeStatus":"ready","runtimeSpecVersion":10400,"runtimeTransactionVersion":2,"metadataVersion":14,"payoutSchemaStatus":"ready","payoutStatus":"ready",
     "finalizedPayments":1,"autoPaymentEnabled":True,"status":"preview","mode":"mixed","feeBps":100,
     "sampleRewardAtomic":"20000000000000000000","payoutCallReady":True}
A.update(dailyPayoutEnabled=True,dailyMinimumPayoutAtomic="100000000000000000",dailyPayoutHourUTC=0,
         profitLoss={key:{"revenueAtomic":A["feeAtomic"],"expensesAtomic":A["payoutActualFeeAtomic"],
                          "netAtomic":str(int(A["feeAtomic"])-int(A["payoutActualFeeAtomic"])),"complete":True}
                     for key in ("24h","7d","30d","all")})
PORTS={"3032":{"protocol":"stratum","rewardMode":"pool","diff":131072},"3033":{"protocol":"stratum","rewardMode":"solo","diff":131072}}
# Deterministic synthetic wallets, with enough rows to exercise pagination.
def demo_address(i):
    alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
    out = ""
    while i:
        i, r = divmod(i, 58)
        out = alphabet[r] + out
    return "nu" + out.rjust(6, "1") + "A" * 40

DEMO_MINERS = {
    mode: [
        {"miner": demo_address(i), "hashrate": (5000 + (n-i)*810) * multiplier,
         "since": int(START)-i*170, "rewardAtomic": str(i*10**17 + i*10**12)}
        for i in range(1,n+1)
    ] for mode,n,multiplier in (("pool",324,1),("solo",87,2))
}
DEMO_SUMMARIES = {
    mode: {"count":len(rows),"hashrate":sum(r["hashrate"] for r in rows),"unit":"H/s"}
    for mode,rows in DEMO_MINERS.items()
}
def connected_preview(params):
    q = {k: v[0] for k,v in parse_qs(params).items()}
    mode = q.get("mode","pool")
    rows = DEMO_MINERS[mode]
    search = q.get("q","").strip()
    rows = [r for r in rows if not search or search in r["miner"]]
    field = q.get("sort","hashrate")
    key = {"connected":lambda r:-r["since"],"reward":lambda r:int(r["rewardAtomic"]),"hashrate":lambda r:r["hashrate"]}[field]
    rows.sort(key=key, reverse=q.get("order","desc")=="desc")
    limit = int(q.get("limit",10))
    page = min(max(1,int(q.get("page",1))),max(1,(len(rows)+limit-1)//limit))
    return {"mode":mode,"modes":DEMO_SUMMARIES,"rows":rows[(page-1)*limit:page*limit],
            "total":len(rows),"page":page,"limit":limit,"updatedAt":int(time.time())}

class Preview(BaseHTTPRequestHandler):
    def log_message(self,*args): pass
    def send(self,data,kind="application/json",status=200):
        if not isinstance(data,bytes):data=json.dumps(data).encode()
        self.send_response(status);self.send_header("Content-Type",kind);self.send_header("Cache-Control","no-store");self.end_headers();self.wfile.write(data)
    def do_GET(self):
        path=urlsplit(self.path).path;now=int(time.time())
        stats={"accepted":158,"rejected":0,"stale":0,"unavailable":0,"acceptanceRatePercent":100,"rejectionRatePercent":0}
        if path in DIRECTORY_ASSETS:
            name, kind = DIRECTORY_ASSETS[path]
            data = (DIRECTORY / name).read_bytes()
            if name == "index.html":
                for marker, value in {
                    b"<!--LOCAL_POOL_NAME-->": b"3DPool",
                    b"<!--LOCAL_POOL_LOGO-->": b'<span class="local-mark">3D</span>',
                    b"<!--LOCAL_POOL_HOST-->": b"pool.numen-network.org",
                    b"<!--LOCAL_ACCOUNT_START-->": b"",
                    b"<!--LOCAL_ACCOUNT_END-->": b"",
                }.items():
                    data = data.replace(marker, value)
            self.send(data, kind)
        elif path=="/api/live/events":
            self.send_response(200);self.send_header("Content-Type","text/event-stream");self.end_headers()
            try:
                while True:
                    ms=int(time.time()*1000)
                    rows=[{"at":ms-j*330,"mode":"pool" if j%4 else "solo","quality":10+j*17%90} for j in range(160)]
                    data={"now":ms,"shares":rows,"seconds":[{"at":ms//1000,"mode":"pool","accepted":3,"rejected":0,"stale":0,"unavailable":0}]}
                    self.wfile.write(("data: "+json.dumps(data)+"\n\n").encode());self.wfile.flush();time.sleep(1)
            except (BrokenPipeError,ConnectionResetError):pass
        elif path=="/api/connected-miners":
            try:self.send(connected_preview(urlsplit(self.path).query))
            except (KeyError,ValueError,ZeroDivisionError):self.send({"message":"Invalid preview query"},status=400)
        elif path=="/api/pool":
            v={"hashrate5min":sum(g["hashrate"] for g in DEMO_SUMMARIES.values()),"hashrateUnit":"H/s","activeMinerCount":411,"activeWorkerCount":411,"activeConnectionCount":411,"minerCount":411,"shareStats":stats,"shareStats10min":stats,
               "network":{"status":"available","hashrate":61690000,"hashrateUnit":"H/s","updatedAt":now,"averageBlockTime":8.94,"finalizedHeight":897883,"sampleBlocks":100,"difficulty":"551319904"}}
            for k in ("1min","10min","30min","1h","6h","1d"):v["hashrate"+k]=150000
            self.send(v)
        elif path.endswith("/pool/history"):
            bucket={"1h":60,"6h":360,"24h":1440,"7d":10080,"30d":43200,"90d":129600}.get(parse_qs(urlsplit(self.path).query).get("window",["1h"])[0],60)
            self.send({"points":[{"time":now-(59-j)*bucket,"hashrate":max(10000,150000+52000*math.sin(j*.5)+28000*math.sin(j*2.2))} for j in range(60)],"hashrateUnit":"H/s","bucketSeconds":bucket,"updatedAt":now})
        elif path.startswith("/api/accounting/miner/"):
            rows=[dict(day=time.strftime("%Y-%m-%d",time.gmtime(now-(29-i)*86400)),poolAtomic=str((i*13%11)*10**16),soloAtomic="0",otherAtomic="0") for i in range(30)]
            self.send(dict(address=path.split("/")[-1],status="preview",dailyUTC=rows,minimumPayoutAtomic=str(10**18),poolUnpaidAtomic=str(6*10**17),soloUnpaidAtomic="0",paidAtomic=str(sum(int(x["poolAtomic"]) for x in rows)-6*10**17),foundHeights=[933158]))
        elif path.startswith("/api/miner/"):
            self.send(dict(activeRigs=["gpu1"],rigs=["gpu1","cpu2"],hashrate1min=81500,hashrate5min=72000,hashrate10min=69000,hashrate30min=84000,hashrate1h=75000,hashrate6h=70000,hashrate1d=71200,hashrateUnit="H/s"))
        elif path.endswith("/accounting"):self.send(A)
        elif path=="/api/branding":self.send({"name":"3DPool — UI Preview","publicHost":"127.0.0.1","poolFeePercent":"1","soloFeePercent":"1","payoutIntervalSeconds":"600","operatorContact":"Synthetic preview data only"})
        elif path=="/api/config/ports":self.send(PORTS)
        elif path=="/api/blocks":
            phase=time.time()-START
            blocks=[] if phase<8 else [{"id":"demo-block","height":897427,"hash":HASH,"rewardMode":"pool","status":"canonical" if phase<16 else "finalized","submission":"imported","foundAt":int(START+8),"rewardAtomic":"20000000000000000000" if phase>=16 else None}]
            self.send({"candidates":len(blocks),"blocks":blocks,"finalized":int(phase>=16),"pending":int(8<=phase<16),"canonical":int(8<=phase<16),"notCanonical":0,"status":"available","chainReady":True,"updatedAt":now,"finalizedHeight":897883})
        elif path=="/api/recent-payouts":self.send({"rows":[{"height":897440,"paidAt":int(time.time())-120,"recipient":WALLET,"rewardMode":"pool","amountAtomic":"19800000000000000000","txHash":HASH}],"hasNext":False})
        else:
            names={"/dashboard/":"index.html","/dashboard":"index.html","/dashboard/style.css":"style.css","/dashboard/app.js":"app.js","/dashboard/numen-logo.svg":"numen-logo.svg"}
            name=names.get(path)
            if not name:self.send({"message":"Not available in the visual preview"},status=404);return
            data=(ASSETS/name).read_bytes()
            if name.endswith(".html"):
                data=data.replace(b'<body class="public-body">',b'<body class="public-body"><div class="preview-banner">DESIGN PREVIEW - synthetic data - no live mining or wallet access</div>')
            kind={"html":"text/html; charset=utf-8","css":"text/css","js":"text/javascript","svg":"image/svg+xml"}[name.rsplit(".",1)[1]]
            self.send(data,kind)
    def do_POST(self):self.send({"message":"Read-only design preview; no changes saved"},status=403)
    do_PUT=do_POST
if __name__=="__main__":
    print("Synthetic local-only preview: http://127.0.0.1:20800/ (directory), /dashboard/")
    ThreadingHTTPServer(("0.0.0.0" if "--container-preview" in sys.argv else "127.0.0.1",20800),Preview).serve_forever()
