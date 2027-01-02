"""Authenticated friend-competition UI regression. Disposable loopback server only."""
import os
import time
from playwright.sync_api import sync_playwright, expect
URL = os.environ.get("GOCHAT_TEST_URL", "http://localhost:8788")
TOKEN = os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith(("http://localhost:", "http://127.0.0.1:")):
    raise SystemExit("Local test instances only")

with sync_playwright() as pw:
    opts = {"args": ["--no-sandbox", "--disable-dev-shm-usage"]}
    if os.environ.get("CHROMIUM_PATH"):
        opts["executable_path"] = os.environ["CHROMIUM_PATH"]
    browser = pw.chromium.launch(**opts)
    contexts = [browser.new_context(viewport={"width": 1280 if i == 0 else 390, "height": 850},
                                    is_mobile=i != 0, has_touch=i != 0) for i in range(3)]
    pages = [c.new_page() for c in contexts]
    errors = []
    for page in pages:
        page.on("pageerror", lambda e: errors.append(str(e)))
        page.on("dialog", lambda d: d.accept())
    owner, member, viewer = pages
    owner.goto(URL)
    expect(owner.get_by_role("heading", name="Set up GoChat")).to_be_visible(timeout=15000)
    owner.get_by_label("Display name").fill("Cup Owner")
    owner.get_by_label("Username").fill("cupowner")
    owner.get_by_label("Password", exact=True).fill("a disposable test password")
    owner.get_by_label("Setup token").fill(TOKEN)
    owner.get_by_role("button", name="Create account").click()
    expect(owner.get_by_role("heading", name="Messages")).to_be_visible()
    for page, name, username in [(member,"Cup Member","cupmember"), (viewer,"Cup Viewer","cupviewer")]:
        token = owner.request.post(URL + "/api/v1/invites", data={}, headers={"Origin": URL}).json()["token"]
        page.goto(URL)
        page.get_by_role("button",name="Have an invitation?").click()
        page.get_by_label("Display name").fill(name)
        page.get_by_label("Username").fill(username)
        page.get_by_label("Password",exact=True).fill("a disposable player password")
        page.get_by_label("Invitation token").fill(token)
        page.get_by_role("button",name="Create account").click()
        expect(page.get_by_role("heading",name="Messages")).to_be_visible()
    owner.get_by_role("button",name="Start a conversation").click()
    owner.get_by_role("button",name="Group",exact=True).click()
    owner.get_by_label("Group name").fill("Cup Friends")
    for name in ["Cup Member","Cup Viewer"]:
        owner.get_by_role("dialog").get_by_role("button",name=name).click()
    owner.get_by_role("dialog").locator("input[type=checkbox]").uncheck()
    owner.get_by_role("button",name="Create conversation (2)").click()
    expect(owner.get_by_role("textbox",name="Write a message…")).to_be_visible()
    for page in [member, viewer]:
        page.locator(".chat-row").filter(has_text="Cup Friends").click()
        expect(page.get_by_role("textbox",name="Write a message…")).to_be_visible()
    chat = owner.request.get(URL + "/api/v1/chats").json()[0]["id"]
    base = URL + "/api/v1/chats/" + chat
    # General list endpoint may be paginated in later versions. The actual
    # competition endpoints are independent and always chat scoped.

    def games(page):
        page.get_by_role("button",name="Invite to play",exact=True).click()
        expect(page.get_by_role("dialog",name="Games")).to_be_visible()
    def competition(page, tab):
        toggle = page.locator(".competition-toggle")
        expect(toggle).to_be_visible(timeout=15000)
        if toggle.get_attribute("aria-expanded") != "true":
            toggle.click()
        page.get_by_role("tab",name=tab,exact=True).click()
    def go_home(page):
        page.locator(".game-back").click()
        expect(page.locator(".competition-toggle")).to_be_visible(timeout=15000)
    def game_state(page, room):
        return page.request.get(URL + "/api/v1/games/" + room).json()
    def tournament(page):
        summary = page.request.get(base + "/tournaments").json()[0]
        assert summary["matches"] == [] # bracket fetched on demand
        return page.request.get(base + "/tournaments/" + summary["id"]).json()

    for page in [owner,member,viewer]:
        games(page)
    competition(owner,"Find a match")
    # Combined v1.7 registry: new two-player-compatible games appear;
    # party-only games (Mafia, Pictionary) never appear in two-player queue.
    options=owner.locator(".competition-panel select option").all_text_contents()
    assert "Chess" in options and "Quiz" in options and "Mafia" not in options and "Pictionary" not in options, options
    owner.get_by_role("button",name="Find an opponent").click()
    expect(owner.get_by_text("Waiting for a friend",exact=False)).to_be_visible()
    competition(member,"Find a match")
    member.get_by_role("button",name="Find an opponent").click()
    expect(member.get_by_role("button",name="Open game invitation")).to_be_visible(timeout=15000)
    expect(owner.get_by_role("button",name="Open game invitation")).to_be_visible(timeout=20000)
    # Third chat member cannot read either user's queue or matched invitation.
    competition(viewer,"Find a match")
    expect(viewer.get_by_role("button",name="Find an opponent")).to_be_visible()
    owner.get_by_role("button",name="Open game invitation").click()
    member.get_by_role("button",name="Open game invitation").click()
    owner.get_by_role("button",name="Accept invitation").click()
    expect(member.locator(".game-board-shell")).to_be_visible(timeout=15000)
    member.get_by_role("button",name="Resign",exact=True).click()
    expect(member.locator(".game-result")).to_be_visible(timeout=15000)
    for page in [owner,member]:
        expect(page.locator(".game-result")).to_be_visible(timeout=15000)
        go_home(page)
    # Create a private, individually accepted tournament from the visible panel.
    competition(owner,"Tournaments")
    owner.get_by_role("button",name="Create tournament").click()
    owner.get_by_label("Tournament name").fill("Friends Cup")
    owner.locator(".competition-people").get_by_role("button",name="Cup Member",exact=False).click()
    owner.get_by_label("Show my results on this chat’s leaderboard",exact=False).check()
    owner.get_by_role("button",name="Send tournament invitations").click()
    expect(owner.get_by_role("heading",name="Friends Cup")).to_be_visible(timeout=15000)
    competition(member,"Tournaments")
    expect(member.locator(".competition-tournament-row").filter(has_text="Friends Cup")).to_be_visible(timeout=20000)
    member.locator(".competition-tournament-row").filter(has_text="Friends Cup").click()
    member.get_by_role("button",name="Accept tournament").click()
    expect(owner.get_by_role("button",name="Start tournament")).to_be_enabled(timeout=20000)
    owner.get_by_role("button",name="Start tournament").click()
    expect(owner.get_by_role("button",name="Open match")).to_be_visible(timeout=15000)
    expect(member.get_by_role("button",name="Open match")).to_be_visible(timeout=20000)
    cup=tournament(owner)
    room=cup["matches"][0]["gameId"]
    owner.get_by_role("button",name="Open match").click()
    member.get_by_role("button",name="Open match").click()
    expect(owner.get_by_text("Tournament match · private to the assigned players")).to_be_visible(timeout=15000)
    assert owner.get_by_role("checkbox",name="Allow chat members to watch").count()==0
    owner.get_by_role("button",name="Accept invitation").click()
    expect(member.locator(".game-participant").filter(has_text="Cup Owner")).to_contain_text("Ready",timeout=15000)
    member.get_by_role("button",name="Accept invitation").click()
    for page in [owner,member]:
        expect(page.locator(".game-board-shell")).to_be_visible(timeout=15000)
    start=game_state(owner,room)
    by_id={p.request.get(URL+"/api/v1/me").json()["id"]:p for p in (owner,member)}
    # Play a legal first move, reload/resume one browser, then finish the match.
    for i,cell in enumerate([0,3,1,4,2]):
        s=game_state(owner,room)
        page=by_id[s["players"][s["view"]["turn"]]["id"]]
        b=page.get_by_role("button",name=f"Cell {cell+1}",exact=True)
        expect(b).to_be_enabled(timeout=15000)
        b.click()
        for attempt in range(60):
            if game_state(owner,room)["revision"]>s["revision"]:
                break
            time.sleep(.1)
        else: raise AssertionError("game move not persisted")
        if i==0:
            member.reload()
            member.locator(".chat-row").filter(has_text="Cup Friends").click()
            games(member);competition(member,"Tournaments")
            member.locator(".competition-tournament-row").filter(has_text="Friends Cup").click()
            member.get_by_role("button",name="Open match").click()
            expect(member.locator(".game-board-shell")).to_be_visible(timeout=15000)
    for page in [owner,member]:
        expect(page.locator(".game-result")).to_be_visible(timeout=15000)
        go_home(page)
    competition(owner,"Tournaments")
    owner.locator(".competition-tournament-row").filter(has_text="Friends Cup").click()
    expect(owner.locator(".competition-outcome")).to_contain_text("Champion")
    competition(viewer,"Tournaments")
    expect(viewer.get_by_text("No tournaments for you in this chat yet.")).to_be_visible()
    competition(viewer,"Leaderboard")
    expect(viewer.locator(".competition-leaderboard")).to_contain_text("Cup Owner",timeout=20000)
    assert viewer.locator(".competition-leaderboard article").count()==1
    assert "Cup Member" not in viewer.locator(".competition-leaderboard").inner_text()
    owner.get_by_role("button",name="Hide my leaderboard results").click()
    expect(viewer.get_by_text("No opted-in tournament results yet.")).to_be_visible(timeout=20000)
    for page in pages:
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth+1"), "outer page overflow"
        assert page.evaluate("document.querySelector('.game-content').scrollWidth <= document.querySelector('.game-content').clientWidth+2"), "competition modal overflow"
    # Direct safety remains enforced at the new UI entry points. The existing
    # shared group still worked above; a blocked direct chat is read-only.
    owner.get_by_role("dialog",name="Games").get_by_role("button",name="Close",exact=True).click()
    member.get_by_role("dialog",name="Games").get_by_role("button",name="Close",exact=True).click()
    member_id=member.request.get(URL+"/api/v1/me").json()["id"]
    direct=owner.request.post(URL+"/api/v1/chats",data={"kind":"direct","encrypted":False,"members":[member_id]},headers={"Origin":URL}).json()["id"]
    response=member.request.post(URL+"/api/v1/chats/"+direct+"/safety",data={"action":"block","confirm":True},headers={"Origin":URL})
    assert response.ok,response.text()
    owner.locator(".chat-row").filter(has_text="Cup Member").click(timeout=15000)
    expect(owner.locator(".chat-blocked-banner")).to_be_visible(timeout=15000)
    games(owner);competition(owner,"Find a match")
    expect(owner.get_by_role("button",name="Find an opponent")).to_be_disabled()
    competition(owner,"Tournaments")
    expect(owner.get_by_role("button",name="Create tournament")).to_be_disabled()
    assert not errors, errors
    browser.close()
    print("Competition browser smoke passed: scoped matchmaking, individual tournament acceptance, real play and reload, consent/revocation, responsive UI.")
