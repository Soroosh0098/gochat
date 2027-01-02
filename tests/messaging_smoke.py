"""Disposable UI regression for messaging experience enhancements."""
import os,re
from playwright.sync_api import sync_playwright,expect
URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8788")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
assert URL.startswith(("http://localhost:","http://127.0.0.1:"))
with sync_playwright() as pw:
    args={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"): args["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**args)
    ctx=browser.new_context(viewport={"width":1280,"height":800})
    peer=browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True)
    headers={"Origin":URL}
    assert ctx.request.post(URL+"/api/v1/setup",headers=headers,data={"username":"owner","name":"Owner","password":"disposable password for test","token":TOKEN}).ok
    inv=ctx.request.post(URL+"/api/v1/invites",headers=headers,data={}).json()["token"]
    assert peer.request.post(URL+"/api/v1/register",headers=headers,data={"username":"member","name":"Member","password":"another disposable password","token":inv}).ok
    chat=ctx.request.post(URL+"/api/v1/chats",headers=headers,data={"kind":"direct","encrypted":False,"members":["member"]}).json()["id"]
    group=ctx.request.post(URL+"/api/v1/chats",headers=headers,data={"kind":"group","encrypted":False,"title":"Study group","members":["member"]}).json()["id"]
    p=ctx.new_page();p.goto(URL);p.get_by_role("button",name=re.compile("Member")).click()
    p.get_by_role("textbox",name="Write a message…").fill("First unread")
    p.get_by_role("button",name="Send",exact=True).click()
    expect(p.locator(".message:not(.pending)").filter(has_text="First unread")).to_have_count(1,timeout=20000)
    q=peer.new_page();q.goto(URL);q.get_by_role("button",name=re.compile("Owner")).click()
    expect(q.get_by_role("button",name="Jump to first unread message")).to_be_visible(timeout=10000)
    q.get_by_role("button",name="Jump to first unread message").click()
    expect(q.locator(".message-focus").filter(has_text="First unread")).to_be_visible()
    p.get_by_role("textbox",name="Write a message…").fill("typing draft")
    expect(q.get_by_role("status").filter(has_text="Typing…")).to_be_visible(timeout=10000)
    p.get_by_role("textbox",name="Write a message…").fill("")
    expect(q.get_by_role("status").filter(has_text="Typing…")).to_have_count(0,timeout=10000)
    msg=p.locator(".message").filter(has_text="First unread")
    msg.get_by_role("button",name="Message actions").click()
    msg.get_by_role("button",name="Pin message",exact=True).click()
    expect(p.get_by_role("button",name=re.compile("Pinned messages"))).to_be_visible()
    p.get_by_role("button",name=re.compile("Pinned messages")).click()
    expect(p.get_by_role("dialog").get_by_role("button",name=re.compile("First unread"))).to_be_visible()
    p.get_by_role("dialog").get_by_role("button",name=re.compile("First unread")).click()
    expect(msg).to_be_visible()
    msg.get_by_role("button",name="Message actions").click()
    msg.get_by_role("button",name="Forward message",exact=True).click()
    dialog=p.get_by_role("dialog",name="Forward message")
    dialog.get_by_role("button",name="Study group").click()
    dialog.get_by_role("button",name="Forward message",exact=True).click()
    expect(p.locator(".message:not(.pending)").filter(has_text="First unread").get_by_text("Forwarded",exact=True)).to_be_visible(timeout=20000)
    saved=ctx.request.get(URL+f"/api/v1/chats/{group}/messages").json()
    assert len(saved)==1 and saved[0]["body"]=="First unread" and saved[0]["forwarded"],saved
    assert len(ctx.request.get(URL+f"/api/v1/chats/{chat}/messages").json())==1
    # Forward a copied file with its original bytes; no source link is retained.
    p.get_by_role("button",name=re.compile("Member")).click()
    p.locator("input[type=file]").set_input_files({"name":"forward.txt","mimeType":"text/plain","buffer":b"file forwarded intact"})
    p.get_by_role("button",name="Send",exact=True).click()
    f=p.locator(".message:not(.pending)").filter(has_text="forward.txt")
    expect(f).to_be_visible(timeout=20000)
    f.get_by_role("button",name="Message actions").click()
    f.get_by_role("button",name="Forward message",exact=True).click()
    dialog=p.get_by_role("dialog",name="Forward message")
    dialog.get_by_role("button",name="Study group").click()
    dialog.get_by_role("button",name="Forward message",exact=True).click()
    expect(p.locator(".message:not(.pending)").filter(has_text="forward.txt").get_by_text("Forwarded",exact=True)).to_be_visible(timeout=20000)
    copied=ctx.request.get(URL+f"/api/v1/chats/{group}/messages").json()[-1]
    assert copied["forwarded"] and copied["attachment"]["name"]=="forward.txt"
    assert ctx.request.get(URL+f"/api/v1/chats/{group}/attachments/"+copied["attachment"]["id"]).body()==b"file forwarded intact"

    assert p.evaluate("document.documentElement.scrollWidth <= innerWidth")
    assert q.evaluate("document.documentElement.scrollWidth <= innerWidth")
    browser.close()
    print("PASS: unread jump, ephemeral typing, pin navigation, explicit forward and responsive bounds")
