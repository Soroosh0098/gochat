"""Disposable local GoChat only: confirmation, one-sided and both-sided chat deletion."""
import os
from secure_test_helpers import open_enrolled_page,send_text
from playwright.sync_api import sync_playwright, expect
URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8788")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith(("http://localhost:","http://127.0.0.1:")):
    raise SystemExit("Local test instances only")
with sync_playwright() as pw:
    launch={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"): launch["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**launch)
    p=browser.new_context(viewport={"width":1280,"height":800})
    q=browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True)
    def post(ctx,path,body):
        r=ctx.request.post(URL+"/api/v1/"+path,data=body,headers={"Origin":URL})
        assert r.ok,(path,r.status,r.text())
        return r.json()
    owner=post(p,"setup",{"username":"deleteowner","name":"Delete Owner","password":"disposable password here","token":TOKEN})
    token=post(p,"invites",{})["token"]
    member=post(q,"register",{"username":"deletemember","name":"Delete Member","password":"another disposable password","token":token})
    chat=post(p,"chats",{"kind":"direct","encrypted":True,"firstContact":True,"members":[member["id"]]})["id"]
    one=open_enrolled_page(p,URL,"deleteowner","disposable password here")
    two=open_enrolled_page(q,URL,"deletemember","another disposable password")
    one.locator(".chat-row").filter(has_text="Delete Member").click()
    two.locator(".chat-row").filter(has_text="Delete Owner").click()
    send_text(one,"Old secret chat")
    expect(two.locator(".message-scroll").get_by_text("Old secret chat",exact=True)).to_be_visible()
    two.get_by_role("button",name="More chat options",exact=True).click()
    two.get_by_role("button",name="Delete conversation",exact=True).click()
    dialog=two.get_by_role("dialog",name="Delete conversation")
    expect(dialog).to_be_visible()
    expect(dialog.get_by_role("radio",name="Delete for me only",exact=False)).to_be_checked()
    assert two.evaluate("document.documentElement.scrollWidth <= innerWidth+1"), "outer page overflow"
    expect(dialog.get_by_role("button",name="Confirm deletion · Delete for me only")).to_be_enabled()
    dialog.get_by_role("button",name="Confirm deletion · Delete for me only").click()
    expect(two.locator(".chat-row")).to_have_count(0)
    expect(one.locator(".message-scroll").get_by_text("Old secret chat",exact=True)).to_be_visible()
    send_text(one,"New chat survives")
    two.locator(".chat-row").filter(has_text="Delete Owner").click(timeout=15000)
    expect(two.locator(".message-scroll").get_by_text("New chat survives",exact=True)).to_be_visible()
    expect(two.locator(".message-scroll").get_by_text("Old secret chat",exact=True)).to_have_count(0)
    two.get_by_role("button",name="More chat options",exact=True).click()
    two.get_by_role("button",name="Delete conversation",exact=True).click()
    dialog.get_by_role("radio",name="Delete for both of us",exact=False).check()
    dialog.get_by_role("button",name="Confirm deletion · Delete for both of us").click()
    expect(two.locator(".chat-row")).to_have_count(0)
    expect(one.locator(".chat-row")).to_have_count(0,timeout=20000)
    fresh=post(p,"chats",{"kind":"direct","encrypted":True,"firstContact":True,"members":[member["id"]]})["id"]
    assert fresh!=chat
    one.locator(".chat-row").filter(has_text="Delete Member").click()
    send_text(one,"Fresh chat")
    two.locator(".chat-row").filter(has_text="Delete Owner").click(timeout=15000)
    expect(two.locator(".message-scroll").get_by_text("Fresh chat",exact=True)).to_be_visible()
    expect(two.locator(".message-scroll").get_by_text("New chat survives",exact=True)).to_have_count(0)
    group=post(p,"chats",{"kind":"group","encrypted":True,"firstContact":True,"title":"Delete Group","members":[member["id"]]})["id"]
    one.locator(".chat-row").filter(has_text="Delete Group").click()
    send_text(one,"Group history")
    two.get_by_role("button",name="Back",exact=True).click()
    two.locator(".chat-row").filter(has_text="Delete Group").click(timeout=15000)
    two.get_by_role("button",name="More chat options",exact=True).click()
    two.get_by_role("button",name="Delete conversation",exact=True).click()
    expect(dialog.get_by_role("radio",name="Delete for both of us",exact=False)).to_have_count(0)
    dialog.get_by_role("button",name="Confirm deletion · Delete for me only").click()
    expect(two.locator(".chat-row").filter(has_text="Delete Group")).to_have_count(0)
    assert p.request.get(URL+f"/api/v1/chats/{group}/messages").json()[0]["secure"]
    expect(one.locator(".secure-clear").filter(has_text="Group history")).to_be_visible()
    browser.close()
    print("PASS: confirmed one-sided and both-sided chat deletion, fresh conversation, mobile and group safeguards")
