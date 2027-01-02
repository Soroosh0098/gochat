"""Fresh disposable local GoChat only: 100-item browser windows and lazy chat loading."""
import os
from playwright.sync_api import sync_playwright, expect
URL = os.environ.get("GOCHAT_TEST_URL", "http://localhost:8788")
TOKEN = os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith(("http://localhost:", "http://127.0.0.1:")):
    raise SystemExit("Local test instances only")
with sync_playwright() as pw:
    launch = {"args": ["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"):
        launch["executable_path"] = os.environ["CHROMIUM_PATH"]
    browser = pw.chromium.launch(**launch)
    p = browser.new_context(viewport={"width": 1280, "height": 800})
    q = browser.new_context()
    def post(ctx, path, body):
        r = ctx.request.post(URL + "/api/v1/" + path, data=body, headers={"Origin": URL})
        assert r.ok, (path, r.status, r.text())
        return r.json()
    post(p, "setup", {"username":"pagerowner","name":"Pager Owner","password":"disposable password here","token":TOKEN})
    token=post(p,"invites",{})["token"]
    member=post(q,"register",{"username":"pagermember","name":"Pager Member","password":"disposable other password here","token":token})
    main=post(p,"chats",{"kind":"group","encrypted":False,"title":"Pagination Main","members":[member["id"]]})["id"]
    for i in range(101):
        post(p,"chats",{"kind":"group","encrypted":False,"title":f"Pagination Group {i:03d}","members":[member["id"]]})
    for i in range(205):
        post(p,f"chats/{main}/messages",{"body":f"Page message {i:03d}","clientId":f"pagination-message-{i:03d}"})
    page=p.new_page()
    seen=[]
    page.on("request", lambda r: seen.append(r.url) if r.method=="GET" and "/messages" in r.url else None)
    page.goto(URL)
    expect(page.locator(".chat-row")).to_have_count(100,timeout=20000)
    assert not seen, seen
    page.get_by_role("button",name="More chats").click()
    expect(page.locator(".chat-row")).to_have_count(2,timeout=10000)
    page.get_by_role("button",name="Previous chats").click()
    expect(page.locator(".chat-row")).to_have_count(100,timeout=10000)
    page.locator(".chat-row").filter(has_text="Pagination Main").click()
    expect(page.locator(".message")).to_have_count(100,timeout=20000)
    expect(page.locator(".message").first).to_contain_text("Page message 105")
    expect(page.locator(".message").last).to_contain_text("Page message 204")
    page.get_by_role("button",name="Load earlier messages").click()
    expect(page.locator(".message").first).to_contain_text("Page message 005")
    expect(page.locator(".message")).to_have_count(100)
    page.get_by_role("button",name="Load earlier messages").click()
    expect(page.locator(".message")).to_have_count(5)
    expect(page.locator(".message").first).to_contain_text("Page message 000")
    expect(page.locator(".message").last).to_contain_text("Page message 004")
    page.get_by_role("button",name="Latest messages").click()
    expect(page.locator(".message")).to_have_count(100)
    expect(page.locator(".message").last).to_contain_text("Page message 204")
    assert all(f"/chats/{main}/messages" in url for url in seen), seen
    browser.close()
    print("Pagination and selected-conversation loading verified")
