"""Authenticated extended games via real GoChat frontend; disposable localhost only."""
import os,time,json
from playwright.sync_api import sync_playwright,expect
URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8788")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
assert URL.startswith(("http://localhost:","http://127.0.0.1:"))
with sync_playwright() as pw:
    args={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"): args["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**args)
    ctx=[browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True) for i in range(13)]
    headers={"Origin":URL}
    password="extended games disposable password"
    def post(c,path,body,expected=None):
        r=c.request.post(URL+"/api/v1/"+path,headers=headers,data=body)
        if expected is not None:
            assert r.status==expected,(path,r.status,r.text())
            return r
        assert r.ok,(path,r.status,r.text())
        return r.json()
    u=[post(ctx[0],"setup",{"username":"arenaowner","name":"Arena Owner","password":password,"token":TOKEN})["id"]]
    for i in range(1,len(ctx)):
        if i==9: time.sleep(61) # preserve production registration rate limit
        invite=post(ctx[0],"invites",{})["token"]
        u.append(post(ctx[i],"register",{"username":f"arenaplayer{i:02}","name":f"Arena Player {i:02}","password":password,"token":invite})["id"])
    chat=post(ctx[0],"chats",{"kind":"group","encrypted":True,"firstContact":True,"title":"Extended Arena","members":u[1:]})["id"]
    errors=[]
    pages={}
    def page(i):
        if i not in pages:
            p=pages[i]=ctx[i].new_page()
            p.on("pageerror",lambda e: errors.append(str(e)))
            p.goto(URL)
            p.locator(".chat-row").filter(has_text="Extended Arena").click(timeout=15000)
        return pages[i]
    owner=page(0); spectator=page(12)
    def state(i,id):
        r=ctx[i].request.get(URL+"/api/v1/games/"+id)
        assert r.ok,(r.status,r.text())
        return r.json()
    def action(i,id,move=None,control="move",revision=None,expected=None):
        return post(ctx[i],f"games/{id}/action",{"revision":state(i,id)["revision"] if revision is None else revision,"action":control,**({"move":move} if move is not None else {})},expected)
    def open_board(i,title,watch=False):
        p=page(i)
        card=p.locator(".game-invite-card").filter(has_text=title).last
        card.get_by_role("button",name="Watch game" if watch else "Open game").click(timeout=20000)
        expect(p.locator(".game-board-shell")).to_be_visible(timeout=15000)
        return p
    def close(p):
        p.get_by_role("dialog",name="Games").get_by_role("button",name="Close",exact=True).click()
    def fits(p):
        expect(p.locator(".game-center-full")).to_be_visible()
        assert p.locator(".game-content").evaluate("(e)=>e.scrollWidth<=e.clientWidth+3"), "game modal horizontal overflow"
    games=[
        ("chess","Chess",2,".strategy-board",{"positionCounts"}),
        ("checkers","Checkers",2,".strategy-board",{"positionCounts"}),
        ("battleship","Battleship",2,".battle-arena",{"ownShips","fleets","nextShip"}),
        ("dots","Dots & Boxes",4,".dots-board",set()),
        ("ludo","Ludo",4,".ludo-board",set()),
        ("dominoes","Dominoes",4,".domino-shell",{"hand","hands","deck"}),
        ("mafia","Mafia",12,".mafia-roster",{"role","roles","revealedRoles","teammates","investigation","myChoice","night","dayVotes"}),
        ("pictionary","Pictionary",10,".draw-canvas",{"word","lastAnswer","deck","prompt"}),
        ("quiz","Quiz",8,".rg-options",{"ownChoice","choices","chosen","questionIds","optionOrders","correct"}),
        ("scattergories","Scattergories",8,".rg-letter-banner",{"own","answers","disputes","letters"}),
    ]
    for kind,title,count,selector,private in games:
        # Create via real UI once, and verify catalog maximum (esp. 12-seat Mafia).
        owner.get_by_role("button",name="Invite to play",exact=True).click()
        d=owner.get_by_role("dialog",name="Games")
        tile=d.locator(".game-tile").filter(has_text=title)
        expect(tile).to_have_count(1)
        tile.click()
        for i in range(1,count):
            d.locator(".game-person").filter(has_text=f"Arena Player {i:02}").click()
        d.get_by_label("Allow chat members to watch").check()
        d.get_by_role("button",name="Send invitation").click()
        expect(d.get_by_text("Waiting for players",exact=True).first).to_be_visible(timeout=15000)
        rooms=ctx[0].request.get(URL+"/api/v1/games").json()
        id=next(r["id"] for r in rooms if r["kind"]==kind)
        for i in range(1,count): action(i,id,control="accept")
        expect(owner.locator(selector)).to_be_visible(timeout=20000); fits(owner)
        s=state(0,id)
        assert len(s["players"])==count and s["status"]=="active"
        # Watcher sees only the explicit public projection and cannot issue moves.
        w=open_board(12,title,True);expect(w.locator(selector)).to_be_visible(timeout=20000)
        projection=state(12,id)["view"]
        assert not private.intersection(projection), (kind,private.intersection(projection))
        assert projection["legal"]==[]
        action(12,id,{"kind":"move"},revision=s["revision"],expected=404)
        fits(w);w.set_viewport_size({"width":844,"height":390});fits(w);w.set_viewport_size({"width":390,"height":844})
        close(w)
        # A valid player move through actual UI or authenticated endpoint depending on phase.
        view=s["view"];turn=view["turn"]
        actor=turn if turn>=0 else 0
        v=state(actor,id)["view"]
        p=owner if actor==0 else open_board(actor,title)
        expect(p.locator(selector)).to_be_visible(timeout=15000)
        fits(p)
        if kind in ("chess","checkers"):
            a=next(x for x in v["legal"] if x["kind"]=="move")
            p.locator(f'[data-strategy-square="{a["from"]}"]').click()
            p.locator(f'[data-strategy-square="{a["to"]}"]').click()
        elif kind=="dots":
            a=v["legal"][0];p.locator(f'[data-edge="{a["to"]}"]').click()
        elif kind=="battleship":
            action(actor,id,{"kind":"random"})
        elif kind=="ludo":
            action(actor,id,{"kind":"roll"})
        elif kind=="dominoes":
            action(actor,id,v["legal"][0])
        elif kind=="mafia":
            actor=next(i for i in range(count) if state(i,id)["view"]["legal"])
            a=state(actor,id)["view"]["legal"][0];action(actor,id,a)
        elif kind=="pictionary":
            action(actor,id,{"kind":"draw","card":json.dumps([{"color":"#1f2937","width":3,"points":[[12,12],[24,24]]}])})
        elif kind=="quiz":
            # Simulate another player winning the revision race just before the
            # browser submits. The UI refreshes and offers deliberate safe retry.
            def collide(route):
                action(1,id,{"kind":"answer","to":1})
                route.continue_()
            pattern=f"**/games/{id}/action"
            p.route(pattern,collide,times=1)
            p.locator('.rg-option').first.click()
            p.locator('.rg-primary').first.click()
            expect(p.get_by_role("button",name="Retry this move")).to_be_visible(timeout=15000)
            p.get_by_role("button",name="Retry this move").click()
            expect(p.get_by_text("Game changed; refreshed.",exact=True)).not_to_be_visible(timeout=15000)
            deadline=time.monotonic()+15
            while state(0,id)["view"].get("ownChoice") is None and time.monotonic()<deadline: time.sleep(.15)
            assert state(0,id)["view"]["ownChoice"]==0
        else:
            action(actor,id,{"kind":"submit","card":json.dumps([""]*len(v["categories"]))})
        deadline=time.monotonic()+15
        while state(0,id)["revision"]<=s["revision"] and time.monotonic()<deadline: time.sleep(.15)
        assert state(0,id)["revision"]>s["revision"],kind
        # A stale simultaneous action is rejected and cannot silently overwrite.
        if kind=="quiz":
            action(1,id,{"kind":"answer","to":1},revision=s["revision"],expected=409)
            assert state(1,id)["view"]["ownChoice"]==1
        if p!=owner:close(p)
        close(owner)
        # Authenticated reconnect/reload uses persisted state and exact room card.
        owner.reload();owner.locator(".chat-row").filter(has_text="Extended Arena").click(timeout=15000)
        p=open_board(0,title);expect(p.locator(selector)).to_be_visible(timeout=15000);close(p)
        assert not errors,errors
        print("PASS",kind,count,flush=True)
    browser.close()
    print("PASS all ten extended games, permissions, 12 seats, reconnect and portrait/landscape",flush=True)
