"""Loopback UI regression for earnings, mobile layout and public financial metrics."""
import os, threading, runpy
from pathlib import Path
from http.server import ThreadingHTTPServer
from playwright.sync_api import sync_playwright, expect

preview = runpy.run_path(str(Path(__file__).with_name("preview-ui.py")))
with ThreadingHTTPServer(("127.0.0.1", 0), preview["Preview"]) as server, sync_playwright() as pw:
    threading.Thread(target=server.serve_forever, daemon=True).start()
    browser = pw.chromium.launch(executable_path=os.environ.get("CHROMIUM", "/usr/bin/chromium"), headless=True)
    page = browser.new_page(viewport={"width": 390, "height": 844})
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    base = f"http://127.0.0.1:{server.server_port}"
    page.goto(base + "/dashboard/",wait_until="domcontentloaded")
    expect(page.locator("#network-share-meter")).to_have_attribute("aria-label", "Pool network share 82.57%")
    assert page.locator("#profit-period option").count() == 4
    expect(page.locator("#daily-policy-details")).to_be_visible()
    expect(page.locator("#connect .policy-pair > div")).to_have_count(4)
    expect(page.locator("#connect .policy-pair > div > span")).to_have_text(
        ["POOL minimum", "Payment cycle", "Daily minimum", "Schedule"])
    expect(page.locator("#account-minimum")).to_have_text("1 NUMN")
    expect(page.locator("#payment-interval")).to_have_text("10 min")
    expect(page.locator("#feature-daily-minimum")).to_have_text("0.1 NUMN")
    expect(page.locator("#feature-daily-hour")).to_have_text("00:00 UTC")
    expect(page.locator("#account-payments")).to_have_class("policy-badge is-enabled")
    for width in [1920, 1440, 1024, 801, 800, 600, 390, 320]:
        page.set_viewport_size({"width": width, "height": 844})
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"), width
        rect = page.locator("main").bounding_box()
        assert rect["width"] <= 1240
        assert abs(rect["x"] - (width - rect["width"]) / 2) <= 1
    page.set_viewport_size({"width": 390, "height": 844})
    page.click("#miner-detail-toggle")
    expect(page.locator("#earnings")).to_be_visible()
    page.fill("#income-address", "nu" + "a"*47)
    page.click("#income-form button")
    expect(page.locator("#income-bars button")).to_have_count(30)
    expect(page.locator("#my-miner-rate")).to_have_text("72 KH/s")
    expect(page.locator("#my-worker-count")).to_have_text("1 / 2")
    page.click("#income-history summary")
    page.select_option("#income-days", "7")
    expect(page.locator("#income-bars button")).to_have_count(7)
    expect(page.locator("#income-eta")).to_contain_text("0.4 NUMN")
    assert page.evaluate("localStorage.getItem('numenPublicAddress')") is None
    assert page.evaluate("document.querySelector('#earnings').scrollWidth <= innerWidth")
    # Existing deployments can return balances without a daily series.
    wallet = "nu" + "a"*47
    data = dict(address=wallet, status="preview", outstandingAtomic="2345678901234567890",
                pendingAtomic="500000000000000000", paidAtomic="19000000000000000000")
    page.route("**/api/accounting/miner/*",lambda r:r.fulfill(json=data))
    page.click("#income-form button")
    expect(page.locator("#my-balances strong").first).to_have_text("≈ 2.345678 NUMN")
    page.locator("#my-balances strong").first.click()
    expect(page.locator("#my-balances strong")).to_have_text(["2.34567890123456789 NUMN","0.5 NUMN","19.0 NUMN"])
    expect(page.locator("#income-history")).to_be_hidden()
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    expect(page.locator("#my-last")).to_have_text("History unavailable")
    expect(page.locator("#daily-status")).to_have_text("Inactive")
    expect(page.locator("#daily-clock")).to_have_text("")
    data.update(dailyPayoutEnabled=True,dailyPayoutHourUTC=0,dailyMinimumPayoutAtomic="100000000000000000")
    data.update(minimumPayoutAtomic="1000000000000000000",poolUnpaidAtomic="600000000000000000",
                payments=[dict(height=80+i, amountAtomic=str((1+i)*10**18), txHash="0x"+"a"*64,
                               rewardMode="pool", paidAt=1799000000+i) for i in range(6)])
    page.click("#income-form button")
    expect(page.locator("#daily-minimum")).to_have_text("0.1 NUMN")
    expect(page.locator("#daily-clock")).to_contain_text("00:00 UTC")
    expect(page.locator("#my-last")).to_have_text("6 NUMN")
    expect(page.locator("#my-last-info")).to_contain_text("#85")
    expect(page.locator("#my-minimum")).to_have_text("1 NUMN")
    expect(page.locator("#my-progress")).to_have_js_property("value",6000)
    page.click("#my-receipts > summary")
    expect(page.locator(".receipt-row")).to_have_count(5)
    page.locator(".receipt-row summary").first.click()
    assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
    page.click("#my-next")
    expect(page.locator(".receipt-row")).to_have_count(1)
    page.click("#my-prev")
    expect(page.locator(".receipt-row")).to_have_count(5)
    page.fill("#income-address", "nu" + "b"*47)
    expect(page.locator("#income-result")).to_be_hidden()
    page.fill("#income-address",wallet)
    data.pop("outstandingAtomic")
    page.click("#income-form button")
    expect(page.locator("#my-balances strong").first).to_have_text("Unavailable")
    page.click("#theme-toggle")
    expect(page.locator("html")).to_have_attribute("data-theme","light")
    page.reload(wait_until="domcontentloaded")
    expect(page.locator("html")).to_have_attribute("data-theme","light")
    page.click("#theme-toggle")
    expect(page.locator("html")).to_have_attribute("data-theme","dark")
    assert page.locator('.pool-tabs button').count()==3
    assert page.locator('[aria-controls="more-stats"]').count()==0
    assert page.locator('[data-legal="guide"]').count()==0
    for name in ["blocks","payouts","miners"]:
        page.click(f'[aria-controls="{name}"]')
        expect(page.locator("#"+name)).to_be_visible()
        expect(page.locator("#overview-last-block")).to_be_visible()
        expect(page.locator("#overview-last-payment")).to_be_visible()
        expect(page.locator("#profit-net")).to_be_visible()
    test_profit=dict(preview["A"])
    test_profit["profitLoss"]={
        "24h":dict(revenueAtomic="1000000000000000000",expensesAtomic="2000000000000000000",netAtomic="-1000000000000000000",complete=True),
        "7d":dict(revenueAtomic="4000000000000000000",expensesAtomic="1000000000000000000",netAtomic="3000000000000000000",complete=True),
        "30d":dict(revenueAtomic="4000000000000000000",expensesAtomic="4000000000000000000",netAtomic="0",complete=True),
        "all":dict(revenueAtomic="5000000000000000000",expensesAtomic="1000000000000000000",complete=False),
    }
    page.route("**/api/accounting",lambda r:r.fulfill(json=test_profit))
    page.evaluate("refreshAccounting()")
    expect(page.locator("#profit-net")).to_have_text("−1 NUMN")
    expect(page.locator("#profit-net")).to_have_class("profit-negative")
    page.select_option("#profit-period", "7d")
    expect(page.locator("#profit-net")).to_have_text("+3 NUMN")
    expect(page.locator("#profit-net")).to_have_class("profit-positive")
    expect(page.locator("#profit-revenue")).to_have_text("4 NUMN")
    page.select_option("#profit-period", "30d")
    expect(page.locator("#profit-net")).to_have_text("0 NUMN")
    assert "profit-positive" not in (page.locator("#profit-net").get_attribute("class") or "")
    page.select_option("#profit-period", "all")
    expect(page.locator("#profit-net")).to_have_text("+4 NUMN")
    expect(page.locator("#profit-net-label")).to_have_text("Recorded net · Partial")
    expect(page.locator("#profit-note")).to_contain_text("Incomplete")
    expect(page.locator("#profit-note")).to_contain_text("Not final")
    test_profit["remainingFeeReviews"]=1
    test_profit["profitLoss"]["all"]["expensesAtomic"]="6000000000000000000"
    page.evaluate("refreshAccounting()")
    expect(page.locator("#profit-net")).to_have_text("−1 NUMN")
    expect(page.locator("#profit-note")).to_contain_text("1 historical fee review.")
    test_profit["profitLoss"]["all"]["expensesAtomic"]="bad"
    page.evaluate("refreshAccounting()")
    expect(page.locator("#profit-net")).to_have_text("Unavailable")
    expect(page.locator("#profit-net-label")).to_have_text("Net P/L")
    test_profit["profitLoss"]["all"]["expensesAtomic"]="1000000000000000000"
    test_profit.update(autoPaymentEnabled=False,dailyPayoutEnabled=False,payoutStatus="disabled")
    page.evaluate("refreshAccounting()")
    expect(page.locator("#auto-payout-state")).to_have_text("Disabled")
    expect(page.locator("#feature-daily-state")).to_have_text("Disabled")
    expect(page.locator("#payment-interval")).to_have_text("Disabled")
    expect(page.locator("#daily-policy-details")).to_be_hidden()
    expect(page.locator("#account-minimum")).to_have_text("1 NUMN")
    page.click("#miner-detail-toggle")
    expect(page.locator("#earnings")).to_be_visible()
    page.click("#miner-detail-close")
    expect(page.locator("#earnings")).to_be_hidden()
    assert page.request.get(base+"/admin/").status==404
    assert page.request.get(base+"/admin-api/finance").status==404
    assert not errors, errors
    browser.close()
    server.shutdown()
print("PASS: earnings, privacy, mobile, public net fees and retired routes")
