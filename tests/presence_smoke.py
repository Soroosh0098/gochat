"""Fresh disposable local GoChat only: real browser presence across multiple connections."""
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
    pctx = browser.new_context(viewport={"width":1280,"height":800})
    qctx = browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True)
    def post(ctx,path,body):
        r=ctx.request.post(URL+"/api/v1/"+path,data=body,headers={"Origin":URL})
        assert r.ok,(path,r.status,r.text())
        return r.json()
    post(pctx,"setup",{"username":"presenceowner","name":"Presence Owner","password":"disposable password here","token":TOKEN})
    token=post(pctx,"invites",{})["token"]
    member=post(qctx,"register",{"username":"presencemember","name":"Presence Member","password":"disposable other password here","token":token})
    direct=post(pctx,"chats",{"kind":"direct","encrypted":True,"firstContact":True,"members":[member["id"]]})["id"]
    group=post(pctx,"chats",{"kind":"group","encrypted":True,"firstContact":True,"title":"Presence Group","members":[member["id"]]})["id"]
    page=pctx.new_page()
    page.goto(URL)
    expect(page.locator(".chat-row")).to_have_count(2)
    row=page.locator(".chat-row").filter(has_text="Presence Member")
    row.click()
    expect(page.locator(".presence-header")).to_have_text("Offline")
    expect(page.locator(".chat-row").filter(has_text="Presence Group").locator(".presence-count")).to_have_text("1 Online")
    seen=[]
    page.on("request",lambda r:seen.append(r.url) if r.method=="GET" and "/api/v1/chats" in r.url else None)
    q=qctx.new_page();q.goto(URL)
    expect(page.locator(".presence-header")).to_have_text("Online",timeout=10000)
    assert any("/chats/presence?" in s for s in seen), seen
    assert not any("/messages" in s for s in seen), seen
    expect(row.locator(".avatar-presence")).to_have_class(__import__("re").compile("is-online"))
    q2=qctx.new_page();q2.goto(URL)
    expect(q2.locator(".chat-row")).to_have_count(2)
    q.close()
    expect(page.locator(".presence-header")).to_have_text("Online")
    # Open group online list and check instant updates on last connection close.
    page.locator(".chat-row").filter(has_text="Presence Group").click()
    expect(page.locator(".presence-header")).to_have_text("2 Online")
    page.locator(".presence-header").click()
    expect(page.get_by_role("button",name="Online members (2)")).to_be_visible(timeout=10000)
    expect(page.get_by_role("dialog").locator(".person")).to_have_count(2)
    q2.close()
    expect(page.get_by_role("button",name="Online members (1)")).to_be_visible(timeout=10000)
    expect(page.get_by_role("dialog").locator(".person")).to_have_count(1)
    page.get_by_role("button",name="All members (2)").click()
    expect(page.get_by_role("dialog").locator(".person").filter(has_text="Presence Member").locator(".member-presence")).to_have_text("Offline")
    browser.close()
    print("Presence UI, scope, multi-connection, no message reload verified")
