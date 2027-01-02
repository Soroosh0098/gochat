"""Disposable local GoChat only: inline invitation delivery and exact-room join."""
import os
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
    third=browser.new_context(viewport={"width":1280,"height":800})
    def post(ctx,path,body):
        r=ctx.request.post(URL+"/api/v1/"+path,data=body,headers={"Origin":URL})
        assert r.ok,(path,r.status,r.text())
        return r.json()
    owner=post(p,"setup",{"username":"inviteowner","name":"Invite Owner","password":"disposable password here","token":TOKEN})
    def register(ctx,uname,name):
        token=post(p,"invites",{})["token"]
        return post(ctx,"register",{"username":uname,"name":name,"password":"another disposable password","token":token})
    member=register(q,"invitemember","Invite Member")
    outsider=register(third,"inviteobserver","Invite Observer")
    chat=post(p,"chats",{"kind":"group","encrypted":True,"firstContact":True,"title":"Game Invite Group","members":[member["id"],outsider["id"]]})["id"]
    one=p.new_page(); two=q.new_page(); three=third.new_page()
    for page in [one,two,three]:
        page.goto(URL)
        page.locator(".chat-row").filter(has_text="Game Invite Group").click(timeout=15000)
    # Two distinct invitations let the test prove the clicked card opens that room.
    first=post(p,f"chats/{chat}/games",{"kind":"tic-tac-toe","players":[member["id"]]})["id"]
    second=post(p,f"chats/{chat}/games",{"kind":"connect-four","players":[member["id"]]})["id"]
    for page in [one,two,three]:
        expect(page.get_by_role("article",name="Game invitation")).to_have_count(2,timeout=20000)
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth+1"), "outer page overflow"
    expect(three.get_by_role("button",name="Review invitation")).to_have_count(0)
    expect(three.get_by_text("This invitation is for selected players.")).to_have_count(2)
    assert three.request.get(URL+f"/api/v1/games/{first}").status==404
    card=two.get_by_role("article",name="Game invitation").filter(has_text="Tic-tac-toe")
    expect(card).to_contain_text("Invite Owner")
    expect(card).to_contain_text("Invite Member")
    expect(card).to_contain_text("Waiting for players")
    card.get_by_role("button",name="Review invitation").click()
    dialog=two.get_by_role("dialog")
    expect(dialog.get_by_role("heading",name="Tic-tac-toe · Game Invite Group")).to_be_visible(timeout=15000)
    dialog.get_by_role("button",name="Accept invitation",exact=True).click()
    expect(dialog.get_by_text("In progress",exact=True).first).to_be_visible(timeout=15000)
    assert q.request.get(URL+f"/api/v1/games/{first}").json()["status"]=="active"
    assert q.request.get(URL+f"/api/v1/games/{second}").json()["status"]=="invited"
    dialog.get_by_role("button",name="Close",exact=True).click()
    expect(card).to_contain_text("In progress",timeout=15000)
    expect(one.get_by_role("article",name="Game invitation").filter(has_text="Tic-tac-toe")).to_contain_text("In progress",timeout=15000)
    # After refresh, the metadata stays; inaccessible room details never surface.
    three.reload()
    three.locator(".chat-row").filter(has_text="Game Invite Group").click(timeout=15000)
    expect(three.get_by_role("article",name="Game invitation")).to_have_count(2)
    expect(three.get_by_role("button",name="Open game")).to_have_count(0)
    browser.close()
    print("PASS: persisted chat game invitations, live status and exact-room acceptance, group outsider guard")
