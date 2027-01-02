"""GoChat 0.6.3 multiplayer/browser regression; disposable local instances only."""
import os
from playwright.sync_api import sync_playwright, expect
URL = os.environ.get("GOCHAT_TEST_URL", "http://localhost:8788")
TOKEN = os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith(("http://localhost:", "http://127.0.0.1:")):
    raise SystemExit("Local test instances only")

with sync_playwright() as pw:
    opts = {"args": ["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"):
        opts["executable_path"] = os.environ["CHROMIUM_PATH"]
    browser = pw.chromium.launch(**opts)
    contexts = [
        browser.new_context(viewport={"width": 1280, "height": 850} if i == 0 else {"width": 390, "height": 844}, is_mobile=i != 0, has_touch=i != 0)
        for i in range(5)
    ]
    pages = [c.new_page() for c in contexts]
    errors = []
    for page in pages:
        page.on("pageerror", lambda e: errors.append(str(e)))
    owner = pages[0]
    names = ["Arena Owner", "Arena One", "Arena Two", "Arena Three", "Arena Four"]
    users = ["arenaowner", "arenaone", "arenatwo", "arenathree", "arenafour"]
    for i, page in enumerate(pages):
        invite = owner.request.post(URL + "/api/v1/invites", data={}, headers={"Origin": URL}).json()["token"] if i else None
        page.goto(URL)
        if i:
            page.get_by_role("button", name="Have an invitation?").click()
        else:
            expect(page.get_by_role("heading", name="Set up GoChat")).to_be_visible(timeout=15000)
        page.get_by_label("Display name").fill(names[i])
        page.get_by_label("Username").fill(users[i])
        page.get_by_label("Password", exact=True).fill("a disposable arena password")
        page.get_by_label("Invitation token" if i else "Setup token").fill(invite if i else TOKEN)
        page.get_by_role("button", name="Create account").click()
        expect(page.get_by_role("heading", name="Messages")).to_be_visible(timeout=15000)
    def state(page, game):
        response = page.request.get(URL + "/api/v1/games/" + game)
        assert response.ok, response.text()
        return response.json()
    def advanced(game, revision):
        for _ in range(75):
            s = state(owner, game)
            if s["revision"] > revision:
                return s
            owner.wait_for_timeout(100)
        raise AssertionError("revision did not advance")
    def close(page):
        page.get_by_role("dialog", name="Games").get_by_role("button", name="Close", exact=True).click()
    def choose_game(kind, count):
        owner.get_by_role("button", name="Invite to play", exact=True).click()
        d = owner.get_by_role("dialog", name="Games")
        d.locator(".game-tile").filter(has_text=kind).click()
        for name in names[1:count]:
            d.locator(".game-person").filter(has_text=name).click()
        d.get_by_role("button", name="Send invitation").click()
        expect(d.get_by_text("Waiting for players", exact=True).first).to_be_visible(timeout=15000)
        game = owner.request.get(URL + "/api/v1/games").json()[0]["id"]
        for page in pages[1:count]:
            invitation = page.locator(".game-invite-card").filter(has_text=kind).last
            expect(invitation).to_be_visible(timeout=15000)
            invitation.get_by_role("button", name="Review invitation").click()
            dialog = page.get_by_role("dialog", name="Games")
            expect(dialog.get_by_role("button", name="Accept invitation")).to_be_visible(timeout=15000)
            dialog.get_by_role("button", name="Accept invitation").click()
        for page in pages[:count]:
            expect(page.locator(".game-board-shell")).to_be_visible(timeout=15000)
        return game

    # Direct chat invitation is a real timeline event; no trip through Games lobby for the recipient.
    owner.get_by_role("button", name="Start a conversation").click()
    owner.get_by_role("dialog").get_by_role("button", name=names[1]).click()
    owner.get_by_role("dialog").locator("input[type=checkbox]").uncheck()
    owner.get_by_role("button", name="Create conversation (1)").click()
    expect(owner.get_by_role("textbox", name="Write a message…")).to_be_visible(timeout=15000)
    pages[1].locator(".chat-row").filter(has_text=names[0]).click()
    direct = choose_game("Tic-tac-toe", 2)
    assert state(owner, direct)["status"] == "active"
    # Immersive mode defaults to full viewport. Toggle remains persistent.
    p = pages[1]
    expect(p.locator(".game-center-full")).to_be_visible()
    p.get_by_role("button", name="Exit full screen").click()
    expect(p.locator(".game-center-full")).to_have_count(0)
    p.get_by_role("button", name="Full screen").click()
    expect(p.locator(".game-center-full")).to_be_visible()
    close(owner)
    close(p)

    # Five-account group and new 5-player variants.
    owner.get_by_role("button", name="New chat").first.click()
    owner.get_by_role("button", name="Group", exact=True).click()
    owner.get_by_label("Group name").fill("Five-player Arena")
    for name in names[1:]:
        owner.get_by_role("dialog").get_by_role("button", name=name).click()
    owner.get_by_role("dialog").locator("input[type=checkbox]").uncheck()
    owner.get_by_role("button", name="Create conversation (4)").click()
    expect(owner.get_by_role("textbox", name="Write a message…")).to_be_visible(timeout=15000)
    for page in pages[1:]:
        # Return from direct chat (only page 1) to the mobile conversation list.
        if page.locator(".chat-row").filter(has_text="Five-player Arena").is_visible() is False:
            back = page.get_by_role("button", name="Back", exact=True)
            if back.is_visible():
                back.click()
        page.locator(".chat-row").filter(has_text="Five-player Arena").click(timeout=15000)
        expect(page.get_by_role("textbox", name="Write a message…")).to_be_visible(timeout=15000)

    def verify_view(page, action_selector=None):
        center = page.locator(".game-center-full")
        expect(center).to_be_visible()
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth+1"), "outer page overflow"
        assert center.evaluate("(e)=>Math.abs(e.getBoundingClientRect().width - innerWidth)<3 && Math.abs(e.getBoundingClientRect().height - innerHeight)<3"), "fullscreen does not occupy viewport"
        assert page.locator(".game-content").evaluate("(e)=>e.scrollWidth<=e.clientWidth+2"), "game modal horizontal overflow"
        turn = page.locator(".game-turn")
        expect(turn).to_be_visible()
        assert turn.evaluate("(e)=>{let b=e.getBoundingClientRect();return b.top>=0&&b.bottom<=innerHeight+2}"), "turn indicator outside viewport"
        if action_selector:
            target = page.locator(action_selector).first
            expect(target).to_be_visible()
            assert target.evaluate("(e)=>{let b=e.getBoundingClientRect();return b.top>=0&&b.bottom<=innerHeight+2&&b.left>=0&&b.right<=innerWidth+2}"), f"action outside viewport ({action_selector})"
        slider = page.locator(".poker-raise-range")
        if slider.count():
            assert slider.evaluate("(e)=>{let b=e.getBoundingClientRect();return b.top>=0&&b.bottom<=innerHeight+2&&b.left>=0&&b.right<=innerWidth+2}"), "raise controls outside viewport"

    snakes = choose_game("Snakes & ladders", 5)
    s = state(owner, snakes)
    assert len(s["players"]) == len(s["view"]["positions"]) == 5
    actor = pages[s["view"]["turn"]]
    expect(actor.locator(".game-turn.mine")).to_have_text("Your turn")
    for p in pages:
        expect(p.locator(".snake-cell")).to_have_count(100)
        verify_view(p, ".physical-roll")
    p = pages[1]
    p.set_viewport_size({"width": 844, "height": 390})
    verify_view(p, ".physical-roll")
    p.screenshot(path="/tmp/gochat-v63-snakes-landscape.png")
    p.set_viewport_size({"width":390,"height":844})
    actor.get_by_role("button", name="Roll dice").click()
    assert 1 <= advanced(snakes, s["revision"])["view"]["die"] <= 6
    for p in pages: close(p)

    haft = choose_game("Haft Khabis",5)
    s = state(owner, haft)
    actor = pages[s["view"]["turn"]]
    own = state(actor, haft)["view"]
    assert len(s["players"]) == len(own["counts"]) == 5 and len(own["hand"]) == 7
    expect(actor.locator(".game-turn.mine")).to_have_text("Your turn")
    for i,p in enumerate(pages):
        expect(p.locator(".card-player")).to_have_count(5)
        verify_view(p, ".card-hand")
    legal = next((a for a in own["legal"] if a["kind"]=="play"), None)
    if legal:
        actor.get_by_role("button", name="Card "+legal["card"], exact=True).click()
        if legal.get("suit"):
            suit = {"S":"Spades","H":"Hearts","D":"Diamonds","C":"Clubs"}[legal["suit"]]
            actor.get_by_role("button", name=suit, exact=True).click()
    else:
        actor.get_by_role("button", name="Draw", exact=True).click()
    advanced(haft, s["revision"])
    for p in pages: close(p)

    poker = choose_game("Texas Hold",5)
    s = state(owner, poker)
    assert len(s["players"]) == len(s["view"]["players"]) == 5
    actor = pages[s["view"]["turn"]]
    expect(actor.locator(".game-turn.mine")).to_have_text("Your turn")
    for p in pages:
        v = state(p, poker)["view"]
        assert len(v["hand"]) == 2 and "deck" not in v and all("cards" not in x for x in v["players"]), "private poker cards leaked"
        expect(p.locator(".poker-own-cards .playing-card")).to_have_count(2)
        expect(p.locator(".poker-opponents .poker-seat")).to_have_count(4)
        verify_view(p, ".poker-action-row")
    p = actor
    original = p.viewport_size
    p.set_viewport_size({"width":390,"height":844})
    verify_view(p, ".poker-action-row")
    p.screenshot(path="/tmp/gochat-v63-poker-portrait.png")
    p.set_viewport_size({"width":844,"height":390})
    verify_view(p, ".poker-action-row")
    p.screenshot(path="/tmp/gochat-v63-poker-landscape.png")
    p.set_viewport_size(original)
    own = state(actor,poker)["view"]
    assert any(a["kind"] in ("check","call") for a in own["legal"])
    actor.locator(".poker-call").click()
    advanced(poker, s["revision"])
    for p in pages: close(p)
    assert not errors, errors
    print("PASS: direct inline invitation and accept, five-player snakes/haft/poker, private cards, server moves, fullscreen portrait and landscape")
    browser.close()
