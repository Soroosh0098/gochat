"""A real remote-style HTTP browser context; no external DNS or Internet."""
import os
from playwright.sync_api import sync_playwright, expect
URL = os.environ.get("GOCHAT_TEST_URL", "http://gochat.test:8790")
TOKEN = os.environ["GOCHAT_TEST_SETUP_TOKEN"]
SIMULATED = os.environ.get("GOCHAT_TEST_SIMULATED_HTTP") == "1"
if URL != "http://gochat.test:8790" and not (SIMULATED and URL == "http://localhost:8790"):
    raise SystemExit("Local mapped test host only")
with sync_playwright() as pw:
    args={"args":["--no-sandbox","--no-proxy-server","--host-resolver-rules=MAP gochat.test 127.0.0.1"]}
    if os.environ.get("CHROMIUM_PATH"): args["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**args)
    def new_page():
        context=browser.new_context()
        if SIMULATED:
            # Local test hosts with restricted DNS can still exercise unavailable
            # secure-context APIs; CI uses the real non-loopback HTTP origin.
            context.add_init_script("Object.defineProperty(window,'isSecureContext',{value:false}); Object.defineProperty(crypto,'randomUUID',{value:undefined}); Object.defineProperty(crypto,'subtle',{value:undefined});")
        return context.new_page()
    p=new_page()
    p.goto(URL)
    expect(p.get_by_role("heading",name="Set up GoChat")).to_be_visible(timeout=15000)
    assert p.evaluate("window.isSecureContext") is False
    expect(p.get_by_text("HTTP mode:",exact=False)).to_be_visible()
    p.get_by_label("Display name").fill("Offline Owner")
    p.get_by_label("Username").fill("offlineowner")
    p.get_by_label("Password",exact=True).fill("a disposable example password")
    p.get_by_label("Setup token").fill(TOKEN)
    p.get_by_role("button",name="Create account").click()
    expect(p.get_by_role("heading",name="Messages")).to_be_visible()
    p.get_by_role("button",name="Settings",exact=True).first.click()
    p.get_by_role("tab",name="Server & invites",exact=True).click()
    p.get_by_role("button",name="Create invitation").click()
    expect(p.get_by_role("textbox",name="Invitation token")).to_have_value(__import__("re").compile(r"^.{40,}$"))
    token=p.get_by_role("textbox",name="Invitation token").input_value(timeout=10000)
    p.get_by_role("button",name="Cancel",exact=True).click()
    q=new_page()
    q.goto(URL)
    q.get_by_role("button",name="Have an invitation?").click()
    q.get_by_label("Display name").fill("Offline Member")
    q.get_by_label("Username").fill("offlinemember")
    q.get_by_label("Password",exact=True).fill("another disposable password")
    q.get_by_label("Invitation token").fill(token)
    q.get_by_role("button",name="Create account").click()
    expect(q.get_by_role("heading",name="Messages")).to_be_visible()
    p.get_by_role("button",name="Start a conversation").click()
    p.get_by_role("dialog").get_by_role("button",name="Offline Member").click()
    expect(p.get_by_role("button",name="Create conversation (1)")).to_be_disabled()
    assert p.get_by_role("dialog").locator("input[type=checkbox]").count()==0
    p.get_by_role("dialog").get_by_role("button",name="Group",exact=True).click()
    p.get_by_role("dialog").get_by_label("Group name").fill("Private group")
    p.get_by_role("dialog").get_by_role("button",name="Offline Member").click()
    expect(p.get_by_role("button",name="Create conversation (1)")).to_be_disabled()
    user=q.request.get(URL+"/api/v1/me").json()["id"]
    payloads=[{"kind":"direct","members":[user],"encrypted":False}]
    if not SIMULATED:payloads.append({"kind":"group","title":"No clear group","members":[user],"encrypted":True})
    for body in payloads:
        result=p.request.post(URL+"/api/v1/chats",data=body,headers={"Origin":URL})
        assert result.status in (400,409) and result.json()["error"] in ("crypto_unavailable","encryption_required")
    assert p.request.get(URL+"/api/v1/chats").json()==[]
    browser.close()
    print("PASS: insecure-context HTTP sign-in, explicit secure-context messaging gate, no plaintext fallback")
