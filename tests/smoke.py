"""Run against a fresh disposable GoChat instance; never use a real server."""
import os
from playwright.sync_api import sync_playwright, expect
URL = os.environ.get("GOCHAT_TEST_URL", "http://localhost:8788")
TOKEN = os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith("http://localhost:") and not URL.startswith("http://127.0.0.1:"):
    raise SystemExit("Local test instances only")
with sync_playwright() as pw:
    launch = {"args": ["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"):
        launch["executable_path"] = os.environ["CHROMIUM_PATH"]
    browser = pw.chromium.launch(**launch)
    owner = browser.new_context(viewport={"width": 1440, "height": 900})
    member = browser.new_context(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True)
    p = owner.new_page()
    errors = []
    p.on("pageerror", lambda e: errors.append(str(e)))
    p.goto(URL)
    expect(p.get_by_role("heading", name="Set up GoChat")).to_be_visible(timeout=15000)
    p.get_by_label("Display name").fill("Test Owner")
    p.get_by_label("Username").fill("testowner")
    p.get_by_label("Password", exact=True).fill("a disposable test password")
    p.get_by_label("Setup token").fill(TOKEN)
    p.get_by_role("button", name="Create account").click()
    expect(p.get_by_role("heading", name="Messages")).to_be_visible()
    p.get_by_role("button", name="Settings", exact=True).first.click()
    expect(p.get_by_role("dialog")).to_be_visible()
    p.get_by_role("button", name="Create invitation").click()
    expect(p.get_by_role("textbox",name="Invitation token")).to_have_value(__import__("re").compile(r"^.{40,}$"))
    token = p.get_by_role("textbox", name="Invitation token").input_value()
    p.get_by_role("button", name="Cancel", exact=True).click()
    q = member.new_page()
    q.on("pageerror", lambda e: errors.append(str(e)))
    q.goto(URL)
    expect(q.get_by_role("heading", name="Welcome back")).to_be_visible()
    q.get_by_role("button", name="Have an invitation?").click()
    q.get_by_label("Display name").fill("Test Member")
    q.get_by_label("Username").fill("testmember")
    q.get_by_label("Password", exact=True).fill("a different test password")
    q.get_by_label("Invitation token").fill(token)
    q.get_by_role("button", name="Create account").click()
    expect(q.get_by_role("heading", name="Messages")).to_be_visible()
    p.get_by_role("button", name="Start a conversation").click()
    p.get_by_role("button", name="Test Member").click()
    p.get_by_role("button", name="Create conversation (1)").click()
    expect(p.get_by_role("textbox", name="Write a message…")).to_be_visible()
    p.get_by_role("textbox", name="Write a message…").fill("سلام از گوچت")
    p.get_by_role("button",name="Send",exact=True).click()
    expect(p.get_by_text("سلام از گوچت", exact=True).last).to_be_visible()
    expect(q.get_by_role("button",name=__import__("re").compile("Test Owner"))).to_be_visible(timeout=20000)
    q.get_by_role("button",name=__import__("re").compile("Test Owner")).click()
    expect(q.get_by_text("سلام از گوچت",exact=True).last).to_be_visible()
    q.get_by_role("textbox",name="Write a message…").fill("Hello back!")
    q.get_by_role("button",name="Send",exact=True).click()
    expect(p.get_by_text("Hello back!",exact=True).last).to_be_visible(timeout=20000)
    # Refresh the actual Go-served build; durable history must survive.
    p.reload()
    p.get_by_role("button",name=__import__("re").compile("Test Member")).click()
    expect(p.get_by_text("Hello back!",exact=True).last).to_be_visible()
    for page in [p,q]:
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"), "horizontal overflow"
        assert page.evaluate("document.documentElement.scrollHeight <= innerHeight+2"), "document vertical overflow"
        assert page.evaluate("Boolean(navigator.serviceWorker) && window.isSecureContext"), "PWA origin"
    q.get_by_role("button",name="Back",exact=True).click()
    q.get_by_role("button",name="Settings",exact=True).click()
    q.get_by_role("combobox").nth(1).select_option("fa")
    q.get_by_role("combobox").nth(0).select_option("dark")
    assert q.locator("html").get_attribute("dir")=="rtl"
    q.get_by_role("button",name="انصراف").click()
    assert q.evaluate("document.documentElement.scrollWidth <= innerWidth")
    p.screenshot(path="/tmp/gochat-desktop.png")
    q.screenshot(path="/tmp/gochat-mobile.png")
    p.evaluate("navigator.serviceWorker.ready")
    cached = p.evaluate("async () => { const keys = await caches.keys(); return (await Promise.all(keys.map(async k => (await (await caches.open(k)).keys()).map(r => new URL(r.url).pathname)))).flat(); }")
    assert "/" in cached and len(cached) > 5 and not any(x.startswith("/api/") for x in cached), cached
    owner.set_offline(True)
    p.reload(wait_until="domcontentloaded")
    expect(p.get_by_role("button", name="Try again")).to_be_visible(timeout=15000)
    assert not p.get_by_text("Hello back!", exact=True).count(), "private data cached in offline shell"
    owner.set_offline(False)
    assert not errors, errors
    print("PASS: owner setup, invitation, two browser sessions, live messaging both directions, history reload, Persian/RTL, theme and desktop/mobile overflow")
    browser.close()
