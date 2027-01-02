"""Disposable UI regression: authorized read-only spectator, revocation, rematch, stats."""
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
    player=browser.new_context()
    watcher=browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True)
    headers={"Origin":URL}
    password="game social disposable password"
    owner=ctx.request.post(URL+"/api/v1/setup",headers=headers,data={"username":"owner","name":"Owner","password":password,"token":TOKEN});assert owner.ok
    def add(c,name):
        inv=ctx.request.post(URL+"/api/v1/invites",headers=headers,data={}).json()["token"]
        r=c.request.post(URL+"/api/v1/register",headers=headers,data={"username":name.lower(),"name":name,"password":password,"token":inv})
        assert r.ok,r.text();return r.json()["id"]
    member=add(player,"Member");add(watcher,"Watcher")
    chat=ctx.request.post(URL+"/api/v1/chats",headers=headers,data={"kind":"group","encrypted":True,"firstContact":True,"title":"Game group","members":["member","watcher"]}).json()["id"]
    base=URL+f"/api/v1/chats/{chat}"
    poker=ctx.request.post(base+"/games",headers=headers,data={"kind":"poker","players":[member],"allowSpectators":True}).json()["id"]
    route=URL+"/api/v1/games/"+poker
    assert player.request.post(route+"/action",headers=headers,data={"revision":1,"action":"accept"}).ok
    turn=ctx.request.get(route).json()["turn"]
    p=ctx.new_page();p.goto(URL);p.get_by_role("button",name=re.compile("Game group")).click()
    q=watcher.new_page();q.goto(URL);q.get_by_role("button",name=re.compile("Game group")).click()
    card=q.locator(".game-invite-card").filter(has_text="Texas Hold")
    expect(card.get_by_role("button",name="Watch game")).to_be_visible(timeout=10000)
    card.get_by_role("button",name="Watch game").click()
    expect(q.get_by_text("Watching · read only",exact=True)).to_be_visible()
    expect(q.locator(".spectator-table")).to_be_visible()
    expect(q.get_by_role("button",name=re.compile("Resign|Fold|Call|Raise"))).to_have_count(0)
    assert q.evaluate("document.querySelector('.game-center').scrollWidth<=innerWidth+1")
    q.set_viewport_size({"width":844,"height":390})
    assert q.evaluate("document.querySelector('.game-center').scrollWidth<=innerWidth+1")
    # Active player gets a turn badge; spectator gets no actionable turn.
    turn_context=ctx if turn==0 else player
    active_page=p if turn==0 else turn_context.new_page()
    if turn!=0:active_page.goto(URL)
    expect(active_page.locator(".game-launch .game-badge").first).to_be_visible(timeout=10000)
    p.locator(".game-invite-card").filter(has_text="Texas Hold").get_by_role("button",name="Open game").click()
    host_dialog=p.get_by_role("dialog",name="Games")
    expect(host_dialog.get_by_label("Allow chat members to watch")).to_be_checked()
    host_dialog.get_by_label("Allow chat members to watch").click()
    expect(host_dialog.get_by_label("Allow chat members to watch")).not_to_be_checked(timeout=10000)
    expect(q.locator(".spectator-table")).to_have_count(0,timeout=15000)
    assert watcher.request.get(route).status==404
    host_dialog.get_by_role("button",name="Close",exact=True).click()
    # Finished game creates a single rematch invite and records personal stats.
    grid=ctx.request.post(base+"/games",headers=headers,data={"kind":"tic-tac-toe","players":[member]}).json()["id"]
    gr=URL+"/api/v1/games/"+grid
    assert player.request.post(gr+"/action",headers=headers,data={"revision":1,"action":"accept"}).ok
    assert player.request.post(gr+"/action",headers=headers,data={"revision":2,"action":"resign"}).ok
    gi=p.locator(".game-invite-card").filter(has_text="Tic-tac-toe")
    expect(gi.get_by_role("button",name="Open game")).to_be_visible(timeout=15000);gi.get_by_role("button",name="Open game").click()
    expect(host_dialog.get_by_role("button",name="Invite to rematch")).to_be_visible()
    host_dialog.get_by_role("button",name="Invite to rematch").click()
    expect(host_dialog.get_by_text("Waiting for players",exact=True).first).to_be_visible(timeout=15000)
    rooms=ctx.request.get(URL+"/api/v1/games").json()
    new=[r for r in rooms if r["kind"]=="tic-tac-toe" and r["status"]=="invited"]
    assert len(new)==1
    host_dialog.get_by_role("button",name="Back",exact=True).click()
    expect(host_dialog.get_by_text("Your game statistics",exact=True)).to_be_visible()
    expect(host_dialog.get_by_text("Wins 1",exact=True)).to_be_visible()
    browser.close()
    print("PASS: live scoped read-only spectator, hidden poker cards, portrait/landscape, turn badge, revocation, rematch and personal statistics")
