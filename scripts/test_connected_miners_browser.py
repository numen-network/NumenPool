#!/usr/bin/env python3
"""Synthetic 411-miner browser test. No live RPC, Redis or wallets."""
import importlib.util
import os
import threading
from http.server import ThreadingHTTPServer
from pathlib import Path
from playwright.sync_api import sync_playwright, expect

spec = importlib.util.spec_from_file_location("preview",Path(__file__).with_name("preview-ui.py"))
preview = importlib.util.module_from_spec(spec)
spec.loader.exec_module(preview)

def main():
    server = ThreadingHTTPServer(("127.0.0.1",0),preview.Preview)
    threading.Thread(target=server.serve_forever,daemon=True).start()
    try:
        with sync_playwright() as p:
            browser=p.chromium.launch(executable_path=os.environ.get("CHROMIUM","/usr/bin/chromium"),headless=True,args=["--no-sandbox"])
            page=browser.new_page(viewport={"width":1280,"height":900})
            errors=[]
            page.on("pageerror",lambda e:errors.append(str(e)))
            page.goto(f"http://127.0.0.1:{server.server_port}/dashboard/")
            rows=page.locator("#connected-miner-rows tr")
            expect(page.locator("#pool-count")).to_have_text("324")
            expect(page.locator("#solo-count")).to_have_text("87")
            expect(rows).to_have_count(10)
            expect(page.locator("#miner-page-info")).to_have_text("1–10 of 324")
            expect(page.locator("#overview-pool-rate")).not_to_have_text("—")
            expect(page.locator("#overview-solo-rate")).not_to_have_text("—")
            wallet=rows.first.locator(".wallet-link").inner_text()
            rows.first.locator(".wallet-link").click()
            expect(page.locator("#earnings")).to_be_visible()
            expect(page.locator("#income-address")).to_have_value(wallet)
            expect(page.locator("#my-miner-rate")).to_have_text("72 KH/s")
            page.click("#miner-detail-close")
            expect(page.locator("#earnings")).to_be_hidden()
            expect(page.locator("#miner-prev")).to_be_disabled()
            page.locator("#miner-next").click()
            expect(page.locator("#miner-page-info")).to_have_text("11–20 of 324")
            first=rows.first.locator("td").first.inner_text()
            page.evaluate("refreshMiner()")
            expect(page.locator("#miner-page-info")).to_have_text("11–20 of 324")
            expect(rows.first.locator("td").first).to_have_text(first)
            page.locator('[data-mode="solo"]').click()
            expect(page.locator("#miner-page-info")).to_have_text("1–10 of 87")
            for control in ("#miner-limit","#miner-sort","#miner-search"):
                expect(page.locator(control)).to_have_count(0)
            expect(rows.first.locator("td").first).to_have_text(preview.DEMO_MINERS["solo"][0]["miner"])
            for _ in range(8): page.locator("#miner-next").click()
            expect(rows).to_have_count(7)
            expect(page.locator("#miner-page-info")).to_have_text("81–87 of 87")
            expect(page.locator("#miner-next")).to_be_disabled()
            page.locator("#miner-prev").click()
            expect(rows).to_have_count(10)
            for width in (1280,1024,768,390,320):
                page.set_viewport_size({"width":width,"height":900})
                assert page.locator(".miner-panel").evaluate("el => el.scrollWidth <= el.clientWidth + 1"),f"miner card overflow at {width}"
                assert page.locator(".miner-table-wrap").evaluate("el => el.scrollWidth <= el.clientWidth + 1"),f"miner table overflow at {width}"
                if os.environ.get("SCREENSHOT") and width in (1280,390):
                    page.locator("#miners").screenshot(path=os.environ["SCREENSHOT"]+f"-{width}.png")
            assert not errors,errors
            browser.close()
    finally:
        server.shutdown()
    print("PASS: 411 synthetic miners, mode tabs, server pagination, refresh, hashrate ordering and responsive layout")
if __name__=="__main__":main()
