"""Fresh disposable local GoChat only: folders, mentions, polls, scheduling and local encrypted search."""
import os, time, datetime
from secure_test_helpers import open_enrolled_page,send_text
from playwright.sync_api import sync_playwright, expect
URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8788")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith(("http://localhost:","http://127.0.0.1:")):raise SystemExit("Local test instances only")
with sync_playwright() as pw:
    launch={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"):launch["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**launch)
    pctx=browser.new_context(viewport={"width":1280,"height":800})
    qctx=browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True)
    def post(ctx,path,body):
        r=ctx.request.post(URL+"/api/v1/"+path,data=body,headers={"Origin":URL})
        assert r.ok,(path,r.status,r.text())
        return r.json()
    ownpass="disposable password here";memberpass="disposable other password here"
    post(pctx,"setup",{"username":"messageowner","name":"Message Owner","password":ownpass,"token":TOKEN})
    token=post(pctx,"invites",{})["token"]
    member=post(qctx,"register",{"username":"messagemember","name":"Message Member","password":memberpass,"token":token})
    direct=post(pctx,"chats",{"kind":"direct","encrypted":True,"firstContact":True,"members":[member["id"]]})["id"]
    p=open_enrolled_page(pctx,URL,"messageowner",ownpass)
    q=open_enrolled_page(qctx,URL,"messagemember",memberpass)
    p.locator(".chat-row").filter(has_text="Message Member").click()
    q.locator(".chat-row").filter(has_text="Message Owner").click()
    p.get_by_role("button",name="More chat options",exact=True).click()
    p.get_by_role("button",name="Chat organization",exact=True).click()
    dialog=p.get_by_role("dialog");dialog.get_by_label("Folder",exact=True).fill("Family")
    dialog.get_by_label("Archive this chat").check()
    dialog.get_by_label("Notifications").select_option("mentions")
    dialog.get_by_role("button",name="Save",exact=True).click()
    expect(p.locator(".chat-row")).to_have_count(0)
    p.get_by_role("button",name="Archived chats",exact=True).click()
    expect(p.locator(".chat-row")).to_have_count(1)
    p.get_by_label("Filter by folder").select_option("Family")
    expect(p.locator(".chat-row")).to_have_count(1)
    expect(q.locator(".chat-title")).to_contain_text("Message Owner")
    # Metadata-only folder preferences remain available, but server-visible
    # mentions, polls and schedules cannot bypass mandatory encryption.
    box=q.get_by_role("textbox",name="Write a message…")
    box.fill("@message")
    expect(q.locator(".mm-mentions")).to_have_count(0)
    marker="Private marker for local search 39c"
    send_text(q,marker)
    expect(p.locator(".secure-clear").filter(has_text=marker)).to_be_visible(timeout=20000)
    denied=pctx.request.post(URL+f"/api/v1/chats/{direct}/scheduled",headers={"Origin":URL},data={"clientId":"actual-ui-worker-0001","body":"Must not send cleartext","dueAt":int(time.time()*1000)+2000})
    assert denied.status==409,denied.text()
    seen=[];q.on("request",lambda r:seen.append(r.url+" "+(r.post_data or "")))
    q.get_by_role("button",name="Search messages",exact=True).click()
    q.get_by_role("textbox",name="Search this conversation").fill("local search 39c")
    expect(q.get_by_role("dialog").locator(".search-result")).to_contain_text(marker)
    assert not any("local+search" in x or "local%20search" in x or "local search" in x for x in seen), seen
    # Close search and check ordinary-only creation explicitly disabled in secure chat.
    q.get_by_role("dialog").get_by_role("button",name="Cancel",exact=True).click()
    for feature in ["Schedule message","Create poll"]:
        q.get_by_role("button",name="More message options",exact=True).click()
        q.get_by_role("button",name=feature,exact=True).click()
        notice="Unencrypted scheduling is disabled" if feature=="Schedule message" else "This action needs an ordinary chat."
        expect(q.get_by_role("dialog").get_by_text(notice,exact=False)).to_be_visible()
        expect(q.get_by_role("dialog").locator("form")).to_have_count(0)
        q.get_by_role("dialog").get_by_role("button",name="Cancel",exact=True).click()
    assert q.evaluate("document.documentElement.scrollWidth <= innerWidth"),"mobile overflow"
    browser.close();print("PASS: archive/folder prefs, plaintext mentions/poll/schedule refusal, encrypted local search, no plaintext request")
