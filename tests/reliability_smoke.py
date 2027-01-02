"""Disposable UI regression: interrupted durable upload, retry without reload,
lost final response, receipt semantics, and recovered text queue."""
import os, re, time
from pathlib import Path
from secure_test_helpers import open_enrolled_page
from playwright.sync_api import sync_playwright, expect
URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8788")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
assert URL.startswith(("http://localhost:","http://127.0.0.1:"))
with sync_playwright() as pw:
    args={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"): args["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**args)
    ctx=browser.new_context()
    peer=browser.new_context()
    headers={"Origin":URL}
    owner=ctx.request.post(URL+"/api/v1/setup",headers=headers,data={"username":"owner","name":"Owner","password":"disposable password for test","token":TOKEN})
    assert owner.ok,owner.text()
    inv=ctx.request.post(URL+"/api/v1/invites",headers=headers,data={}).json()["token"]
    member=peer.request.post(URL+"/api/v1/register",headers=headers,data={"username":"member","name":"Member","password":"another disposable password","token":inv})
    assert member.ok,member.text()
    chat=ctx.request.post(URL+"/api/v1/chats",headers=headers,data={"kind":"direct","encrypted":True,"firstContact":True,"members":["member"]}).json()["id"]
    p=open_enrolled_page(ctx,URL,"owner","disposable password for test")
    q=open_enrolled_page(peer,URL,"member","another disposable password")
    p.get_by_role("button",name=re.compile("Member")).click()
    data=bytes(range(256))*6000
    parts=[]; fail={"part":True,"finish":True}
    def interrupt(route):
        path=route.request.url
        if "/part?" in path:
            offset=int(path.split("offset=")[-1]);parts.append(offset)
            if offset>0 and fail["part"]: fail["part"]=False;route.abort();return
        if path.endswith("/finish") and fail["finish"]:
            fail["finish"]=False
            response=route.fetch();assert response.ok,response.text();route.abort();return
        route.continue_()
    p.route("**/uploads/**",interrupt)
    p.locator("input[type=file]").set_input_files({"name":"resume.bin","mimeType":"application/octet-stream","buffer":data})
    p.get_by_role("button",name="Send",exact=True).click()
    opening=p.get_by_role("button",name="Open encrypted message",exact=True)
    expect(opening).to_be_visible(timeout=45000)
    opening.click()
    expect(p.locator(".file-card").filter(has_text="resume.bin")).to_have_count(1,timeout=45000)
    assert parts.count(0)==1,parts
    assert parts.count(524288)>=2,parts
    saved=ctx.request.get(URL+f"/api/v1/chats/{chat}/messages").json()
    assert len(saved)==1,saved
    assert saved[0]["secure"] and "resume.bin" not in str(saved)
    with p.expect_download() as event:
        p.locator(".file-card").filter(has_text="resume.bin").click()
    assert Path(event.value.path()).read_bytes()==data
    # Abort first text submit, allow the retry automatically without page reload.
    text_attempts=[]
    def text_route(route):
        if route.request.method=="POST":
            text_attempts.append(route.request.post_data_json["clientId"])
            if len(text_attempts)==1:route.abort();return
        route.continue_()
    p.route(re.compile(r"/api/v1/chats/[^/]+/encrypted$"),text_route)
    p.get_by_role("textbox",name="Write a message…").fill("automatic retry without reload")
    p.get_by_role("button",name="Send",exact=True).click()
    expect(p.locator(".message:not(.pending)").filter(has_text="automatic retry without reload")).to_have_count(1,timeout=30000)
    assert len(text_attempts)>=2 and len(set(text_attempts))==1,text_attempts
    # A recipient can acknowledge delivery before marking read.
    message=ctx.request.get(URL+f"/api/v1/chats/{chat}/messages").json()[-1]
    path=URL+f"/api/v1/chats/{chat}"
    assert peer.request.post(path+"/delivered",headers=headers,data={"through":message["id"]}).ok
    expect(p.locator(".message").filter(has_text="automatic retry without reload").get_by_label("Delivered to all recipients")).to_be_visible(timeout=20000)
    q.get_by_role("button",name=re.compile("Owner")).click()
    expect(q.locator(".message").filter(has_text="automatic retry without reload")).to_be_visible()
    expect(p.locator(".message").filter(has_text="automatic retry without reload").get_by_label("Read by all recipients")).to_be_visible(timeout=20000)
    browser.close()
    print("PASS: checkpoint resume after interruption, lost commit response, exact file, idempotent automatic retry and delivery/read status")
