"""Exercise the activity tables using only local synthetic data."""
import os
import threading
import time
from http.server import ThreadingHTTPServer
from playwright.sync_api import sync_playwright, expect
from test_dashboard_browser import Handler, ROOT

def main():
    os.chdir(ROOT/"api/dashboard")
    server=ThreadingHTTPServer(("127.0.0.1",0),Handler)
    threading.Thread(target=server.serve_forever,daemon=True).start()
    try:
        with sync_playwright() as pw:
            browser=pw.chromium.launch(executable_path=os.environ.get("CHROMIUM","/usr/bin/chromium"),headless=True,args=["--no-sandbox"])
            page=browser.new_page(viewport={"width":1440,"height":970})
            errors=[]
            page.on("pageerror",lambda e:errors.append(str(e)))
            now=int(time.time())
            blocks=[dict(height=933158-i,id=str(i),status="finalized",submission="imported",foundAt=now-600*i,rewardMode="pool",rewardAtomic="20000000000000000000") for i in range(100)]
            payments=[dict(height=933100-i,recipient="nuDemoAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA12345",amountAtomic="19800000000000000000",rewardMode="pool",txHash="0x"+"a"*64) for i in range(10)]
            payments[1]["paidAt"]=now-500
            page.route("**/api/blocks",lambda r:r.fulfill(json=dict(status="available",candidates=114,finalized=112,blocks=blocks)))
            page.route("**/api/recent-payouts?*",lambda r:r.fulfill(json=dict(
                rows=payments if "page=0" in r.request.url else [dict(p,height=p["height"]-10) for p in payments[:3]],
                hasNext="page=0" in r.request.url)))
            page.goto(f"http://127.0.0.1:{server.server_port}/dashboard/",wait_until="domcontentloaded")
            page.click('[aria-controls="blocks"]')
            rows=page.locator("#block-rows tr")
            expect(rows).to_have_count(10)
            expect(page.locator("#block-page")).to_have_text("Page 1 / 10")
            expect(page.locator("#block-finalized")).to_have_text("112")
            expect(page.locator("#block-prev")).to_be_disabled()
            expect(page.locator("#last-payment")).to_contain_text("#933,100")
            expect(page.locator("#overview-last-payment")).to_have_text("#933,100")
            expect(page.locator("#overview-block-count")).to_have_text("112")
            expect(page.locator("#last-payment")).to_contain_text("Time unavailable")
            payments[0]["paidAt"]=now-3600
            page.evaluate("refreshPayouts()")
            expect(page.locator("#last-payment time")).to_have_text(time.strftime("%Y-%m-%d %H:%M:%S UTC",time.gmtime(now-3600)))
            expect(page.locator("#last-payment")).to_contain_text("ago")
            expect(page.locator("#overview-last-payment")).to_contain_text("ago")
            expect(page.locator("#payout-rows tr").nth(1).locator("td").nth(2)).to_contain_text("ago")
            if os.getenv("SCREENSHOT"):
                page.locator(".activity-grid").screenshot(path=os.environ["SCREENSHOT"])
            page.click("#block-next")
            page.evaluate("refreshBlocks()")
            expect(page.locator("#block-page")).to_have_text("Page 2 / 10")
            expect(rows.first).to_contain_text("#933,148")
            for _ in range(8): page.click("#block-next")
            expect(page.locator("#block-next")).to_be_disabled()
            expect(rows.last).to_contain_text("#933,059")
            del blocks[23:]
            page.evaluate("refreshBlocks()")
            expect(rows).to_have_count(3)
            expect(page.locator("#block-page")).to_have_text("Page 3 / 3")
            page.set_viewport_size({"width":360,"height":760})
            page.click("#block-prev")
            expect(rows).to_have_count(10)
            assert page.locator("#block-nav").evaluate("el=>el.scrollWidth<=el.clientWidth+1")
            del blocks[10:]
            page.evaluate("refreshBlocks()")
            expect(page.locator("#block-nav")).to_be_visible()
            expect(page.locator("#block-prev")).to_be_disabled()
            expect(page.locator("#block-next")).to_be_disabled()
            blocks.clear()
            page.evaluate("refreshBlocks()")
            expect(rows).to_have_count(1)
            expect(page.locator("#block-nav")).to_be_visible()
            expect(page.locator("#block-prev")).to_be_disabled()
            expect(page.locator("#block-next")).to_be_disabled()
            page.route("**/api/accounting/miner/*", lambda r:r.fulfill(json=dict(
                address=payments[0]["recipient"],outstandingAtomic="1000000000000000000",
                pendingAtomic="0",paidAtomic="0",status="preview")))
            page.click('[aria-controls="payouts"]')
            expect(page.locator("#payout-rows tr")).to_have_count(10)
            page.click("#payout-next")
            expect(page.locator("#payout-rows tr")).to_have_count(3)
            expect(page.locator("#payout-next")).to_be_disabled()
            expect(page.locator("#overview-last-payment")).to_contain_text("ago")
            page.click("#payout-prev")
            expect(page.locator("#payout-rows tr")).to_have_count(10)
            recipient=page.locator("#payout-rows .wallet-link").first
            expect(recipient).to_have_text(payments[0]["recipient"])
            for width in [320,390,768,1024,1440]:
                page.set_viewport_size({"width":width,"height":860})
                assert recipient.evaluate("el=>el.scrollWidth<=el.clientWidth+1 && el.scrollHeight<=el.clientHeight+1"), width
                assert page.evaluate("document.documentElement.scrollWidth<=innerWidth"), width
            recipient.click()
            expect(page.locator("#miners")).to_be_visible()
            expect(page.locator("#earnings")).to_be_visible()
            expect(page.locator("#income-address")).to_have_value(payments[0]["recipient"])
            expect(page.locator("#income-save")).not_to_be_checked()
            expect(page.locator("#my-balances")).to_contain_text("1.0 NUMN")
            assert not errors,errors
            browser.close()
    finally:
        server.shutdown()
    print("PASS: block pages, totals, refresh, shrinking history, mobile, empty state and payment fallback")

if __name__=="__main__":
    main()
