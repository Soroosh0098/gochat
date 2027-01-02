"""Browser multiplayer regression against a fresh disposable GoChat instance."""
import os
from playwright.sync_api import sync_playwright, expect
URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8788")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith(("http://localhost:","http://127.0.0.1:")):
    raise SystemExit("Local test instances only")
with sync_playwright() as pw:
    opts={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"):opts["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**opts)
    contexts=[browser.new_context(viewport={"width":1280 if i==0 else 390,"height":850},is_mobile=i!=0,has_touch=i!=0) for i in range(4)]
    pages=[c.new_page() for c in contexts]
    errors=[]
    for page in pages: page.on("pageerror",lambda e: errors.append(str(e)))
    owner=pages[0]
    owner.goto(URL)
    expect(owner.get_by_role("heading",name="Set up GoChat")).to_be_visible(timeout=15000)
    owner.get_by_label("Display name").fill("Game Owner")
    owner.get_by_label("Username").fill("gameowner")
    owner.get_by_label("Password",exact=True).fill("a disposable test password")
    owner.get_by_label("Setup token").fill(TOKEN)
    owner.get_by_role("button",name="Create account").click()
    expect(owner.get_by_role("heading",name="Messages")).to_be_visible()
    names=["Game Owner","Player One","Player Two","Player Three"]
    users=["gameowner","playerone","playertwo","playerthree"]
    for i,page in enumerate(pages[1:],1):
        token=owner.request.post(URL+"/api/v1/invites",data={},headers={"Origin":URL}).json()["token"]
        page.goto(URL)
        page.get_by_role("button",name="Have an invitation?").click()
        page.get_by_label("Display name").fill(names[i])
        page.get_by_label("Username").fill(users[i])
        page.get_by_label("Password",exact=True).fill("a different test password")
        page.get_by_label("Invitation token").fill(token)
        page.get_by_role("button",name="Create account").click()
        expect(page.get_by_role("heading",name="Messages")).to_be_visible()
    owner.get_by_role("button",name="Start a conversation").click()
    owner.get_by_role("button",name="Group",exact=True).click()
    owner.get_by_label("Group name").fill("Game Night")
    for name in names[1:]:owner.get_by_role("dialog").get_by_role("button",name=name).click()
    owner.get_by_role("dialog").locator("input[type=checkbox]").uncheck()
    owner.get_by_role("button",name="Create conversation (3)").click()
    expect(owner.get_by_role("textbox",name="Write a message…")).to_be_visible()
    for page in pages[1:]:
        page.locator(".chat-row").filter(has_text="Game Night").click()
        expect(page.get_by_role("textbox",name="Write a message…")).to_be_visible(timeout=15000)
    def open_games(page):
        page.get_by_role("button",name="Invite to play",exact=True).click()
        expect(page.get_by_role("dialog",name="Games")).to_be_visible()
    def close_games(page):
        page.get_by_role("dialog",name="Games").get_by_role("button",name="Close",exact=True).click()
    def new_game(kind,n):
        open_games(owner)
        dialog=owner.get_by_role("dialog",name="Games")
        dialog.locator(".game-tile").filter(has_text=kind).click()
        for name in names[1:n]:dialog.locator(".game-person").filter(has_text=name).click()
        dialog.get_by_role("button",name="Send invitation").click()
        expect(dialog.get_by_text("Waiting for players",exact=True).first).to_be_visible(timeout=15000)
        for i in range(1,n):
            page=pages[i];open_games(page)
            mine=page.get_by_role("dialog",name="Games")
            mine.locator(".game-room-row").filter(has_text=kind).filter(has_text="Waiting for players").first.click()
            mine.get_by_role("button",name="Accept invitation").click()
        for page in pages[:n]:
            expect(page.locator(".game-board-shell")).to_be_visible(timeout=15000)
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth+1"), "outer page overflow"
            assert page.evaluate("document.querySelector('.game-content').scrollWidth <= document.querySelector('.game-content').clientWidth+2"), "game modal overflow"
        return owner.request.get(URL+"/api/v1/games").json()[0]["id"]
    def state(page,id):
        return page.request.get(URL+"/api/v1/games/"+id).json()
    def wait_revision(page,id,previous):
        for _ in range(50):
            s=state(page,id)
            if s["revision"]>previous:return s
            page.wait_for_timeout(100)
        raise AssertionError("game revision did not advance")
    def next_actor(id,n):
        s=state(owner,id); assert s["status"]=="active"
        i=s["view"]["turn"]
        return pages[i],s
    def close_all(n):
        for p in pages[:n]:close_games(p)
    # Complete a real tic-tac-toe match with two human browser contexts.
    id=new_game("Tic-tac-toe",2)
    for cell in [1,4,2,5,3]:
        page,s=next_actor(id,2)
        b=page.get_by_role("button",name=f"Cell {cell}",exact=True)
        expect(b).to_be_enabled(timeout=15000)
        b.click()
        wait_revision(owner,id,s["revision"])
    for p in pages[:2]:expect(p.locator(".game-result")).to_be_visible(timeout=15000)
    assert state(owner,id)["status"]=="finished"
    close_all(2)
    # Connect Four validates actual drop and reload/resume.
    id=new_game("Connect Four",2);page,s=next_actor(id,2)
    col=page.get_by_role("button",name="Drop column 3")
    expect(col).to_be_enabled(timeout=15000);col.click()
    after=wait_revision(owner,id,s["revision"]);assert after["view"]["cells"][37]>=0
    old_viewport=page.viewport_size
    page.set_viewport_size({"width":844,"height":390})
    expect(page.locator(".connect-board .physical-disc")).to_be_visible(timeout=15000)
    # Wait for the authoritative drop animation and responsive layout to settle,
    # not a mid-fall/viewport-transition bounding box.
    page.wait_for_function("""() => {
      const d=document.querySelector('.connect-board .physical-disc');
      return d && d.getAnimations().every(a=>a.playState!=='running') &&
        document.querySelectorAll('.connect-board .grid-cell').length===42;
    }""",timeout=5000)
    board_rect=page.locator(".grid-cells").bounding_box()
    disc_rect=page.locator(".physical-disc .disc-solid").first.bounding_box()
    assert board_rect and board_rect['y']+board_rect['height']<=392,board_rect
    assert disc_rect and abs(disc_rect['width']-disc_rect['height'])<=3,disc_rect
    hole=page.locator('.connect-board .hole-solid').first.bounding_box()
    assert hole and abs(hole['width']-hole['height'])<=3,hole
    page.set_viewport_size(old_viewport)
    close_all(2);pages[1].reload();pages[1].locator(".chat-row").filter(has_text="Game Night").click()
    open_games(pages[1]);pages[1].locator(".game-room-row").filter(has_text="Connect Four").click()
    expect(pages[1].locator(".connect-board .filled")).to_have_count(1,timeout=15000)
    close_games(pages[1])
    # Backgammon selects a legal source and destination on the board.
    id=new_game("Backgammon",2);page,s=next_actor(id,2);own=state(page,id);legal=own["view"]["legal"]
    a=next(x for x in legal if x["kind"]=="move")
    page.get_by_role("button",name=f"Point {a['from']},",exact=False).click()
    dest=page.get_by_role("button",name=f"Point {a['to']},",exact=False)
    expect(dest).to_be_enabled();dest.click()
    wait_revision(owner,id,s["revision"]);owner.screenshot(path="/tmp/gochat-backgammon.png")
    close_all(2)
    # Snakes and ladders has a 100-square board and server roll.
    id=new_game("Snakes & ladders",3);page,s=next_actor(id,3)
    expect(page.locator(".snake-cell")).to_have_count(100);page.get_by_role("button",name="Roll dice").click()
    after=wait_revision(owner,id,s["revision"]);assert 1<=after["view"]["die"]<=6
    pages[1].screenshot(path="/tmp/gochat-snakes-mobile.png")
    close_all(3)
    # Four-way Hokm: choose trump, then play and see the table in another browser.
    id=new_game("Hokm",4);page,s=next_actor(id,4);phase=state(page,id)["view"]
    assert phase["phase"]=="trump" and len(phase["hand"])==5
    page.get_by_role("button",name="Spades",exact=True).click()
    after=wait_revision(owner,id,s["revision"]);assert after["view"]["trump"]=="S"
    # All 13 cards, including first and last, must remain reachable on a
    # desktop or phone. An overflowing centered hand can clip its leading cards.
    for player in pages:
        hand=player.locator(".card-hand .playing-card")
        expect(hand).to_have_count(13,timeout=15000)
        for elt in (hand.first,hand.last):
            elt.scroll_into_view_if_needed()
            assert elt.evaluate("e=>{const c=e.getBoundingClientRect(),h=e.closest('.card-hand').getBoundingClientRect();return c.left+c.width/2>=h.left&&c.left+c.width/2<=h.right&&c.top+c.height/2>=h.top&&c.top+c.height/2<=h.bottom}"),"card clipped inside hand"
    page,s=next_actor(id,4);own=state(page,id)["view"];legal=next(x for x in own["legal"] if x["kind"]=="play")
    card=page.get_by_role("button",name="Card "+legal["card"],exact=True);expect(card).to_be_enabled(timeout=15000);card.click()
    wait_revision(owner,id,s["revision"]);expect(pages[2].locator(".trick-cards .playing-card")).to_have_count(1,timeout=15000)
    pages[2].screenshot(path="/tmp/gochat-hokm-mobile.png")
    close_all(4)
    # Haft Khabis: only one's own hand is visible, and valid card/draw advances play.
    id=new_game("Haft Khabis",4);page,s=next_actor(id,4);own=state(page,id)["view"]
    assert len(own["hand"])==7 and "hands" not in own and "deck" not in own
    page.get_by_role("button",name="Draw",exact=True).click()
    after=wait_revision(owner,id,s["revision"]);assert after["view"]["turn"]!=s["view"]["turn"]
    close_all(4)
    assert not errors,errors
    print("PASS: real browser invitations, six games, four independent accounts, legal actions, card privacy, durable reload, and responsive boards")
    browser.close()
