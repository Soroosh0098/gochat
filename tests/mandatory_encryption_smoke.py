"""Fresh first contact, key rotation and legacy chat migration; local fixtures only."""
import os, re, time
from playwright.sync_api import sync_playwright,expect
URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8795")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
assert URL.startswith(("http://localhost:","http://127.0.0.1:"))
PW="disposable first-contact test password"
headers={"Origin":URL}
def post(page,path,body,status=200):
    r=page.request.post(URL+"/api/v1/"+path,data=body,headers=headers)
    assert r.status==status,(path,r.status,r.text())
    return r.json()
def api(page,path):
    r=page.request.get(URL+"/api/v1/"+path)
    assert r.ok,(path,r.status,r.text())
    return r.json()
def identity(page):
    return api(page,"crypto/devices")
def account(page):
    return api(page,"me")["id"]
def send(page,text):
    page.get_by_role("textbox",name="Write a message…").fill(text)
    page.get_by_role("button",name="Send",exact=True).click()
def setup(page,username,name,token,new_owner=False):
    page.goto(URL)
    if not new_owner:page.get_by_role("button",name="Have an invitation?").click()
    page.get_by_label("Display name").fill(name)
    page.get_by_label("Username").fill(username)
    page.get_by_label("Password",exact=True).fill(PW)
    page.get_by_label("Setup token" if new_owner else "Invitation token").fill(token)
    page.get_by_role("button",name="Create account").click()
    expect(page.get_by_role("heading",name="Messages")).to_be_visible(timeout=20000)
    assert len(identity(page))==1 and identity(page)[0]["active"], "first device not auto-enrolled"
def new_chat(page,peer,group=None):
    if page.get_by_role("button",name="Start a conversation").count():
        page.get_by_role("button",name="Start a conversation").click()
    else:page.get_by_role("button",name="New chat",exact=True).last.click()
    dialog=page.get_by_role("dialog")
    expect(dialog.get_by_text("End-to-end encrypted (preview)")).to_be_visible()
    if group:
        dialog.get_by_role("button",name="Group",exact=True).click()
        dialog.get_by_label("Group name").fill(group)
    dialog.get_by_role("button",name=peer).click()
    dialog.get_by_role("button",name="Create conversation (1)").click()
    expect(page.get_by_role("textbox",name="Write a message…")).to_be_visible(timeout=15000)
def row(page,peer,secure=True):
    match=".chat-row:has(.chat-lock)" if secure else ".chat-row:not(:has(.chat-lock))"
    return page.locator(match).filter(has_text=peer)
def secure_body(page,marker):
    return page.locator(".secure-clear").filter(has_text=marker)
with sync_playwright() as pw:
    opts={"args":["--no-sandbox","--disable-dev-shm-usage"]}
    if os.environ.get("CHROMIUM_PATH"):opts["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**opts)
    c1=browser.new_context(viewport={"width":1280,"height":850})
    c2=browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True)
    p=c1.new_page();q=c2.new_page()
    errors=[]
    for page in [p,q]:page.on("pageerror",lambda e:errors.append(str(e)))
    setup(p,"firstowner","First Owner",TOKEN,True)
    setup(q,"firstpeer","First Peer",post(p,"invites",{},201)["token"])
    p_device=identity(p)[0]["id"];q_device=identity(q)[0]["id"]
    # No plaintext creation, even through an older API client.
    denied=p.request.post(URL+"/api/v1/chats",data={"kind":"direct","members":[account(q)],"encrypted":False},headers=headers)
    assert denied.status==409
    new_chat(p,"First Peer")
    chat=next(x["id"] for x in api(p,"chats") if x["encrypted"] and x["kind"]=="direct")
    assert api(p,f"chats/{chat}/devices")["firstContact"]
    expect(row(q,"First Owner",True)).to_be_visible(timeout=15000)
    row(q,"First Owner",True).click()
    expect(p.get_by_text("Encrypted · identity not independently verified",exact=True)).to_be_visible(timeout=15000)
    expect(q.get_by_text("Encrypted · identity not independently verified",exact=True)).to_be_visible(timeout=15000)
    posts=[]
    for page in [p,q]:
        page.on("request",lambda r:posts.append(r.post_data or "") if r.method=="POST" and (r.url.endswith("/encrypted") or r.url.endswith("/messages")) else None)
    marker="Automatic E2EE first contact 76502"
    send(p,marker)
    expect(secure_body(q,marker)).to_be_visible(timeout=20000)
    reply="Encrypted reply 93214"
    send(q,reply)
    expect(secure_body(p,reply)).to_be_visible(timeout=20000)
    assert not any(marker in x or reply in x for x in posts),posts
    history=api(p,f"chats/{chat}/messages")
    assert len(history)==2 and all(m["secure"] and m["body"]=="" for m in history),history
    assert {m["senderDeviceId"] for m in history}=={p_device,q_device}
    # A browser may retain a legacy plaintext outbox item through an upgrade.
    # Convert it locally and persist only the ciphertext before network retry.
    legacy_pending="Legacy offline pending must encrypt 7239"
    p.evaluate("""async ({owner,chat,body})=>{const db=await new Promise((ok,no)=>{const req=indexedDB.open('gochat-private-v1',1);req.onsuccess=()=>ok(req.result);req.onerror=()=>no(req.error)}); await new Promise((ok,no)=>{const tx=db.transaction('account','readwrite'),store=tx.objectStore('account'),r=store.get(owner);r.onsuccess=()=>{const old=r.result||{drafts:{},pending:[]};store.put({...old,pending:[...old.pending,{chat,clientId:'legacy-pending-7239',body}]},owner)};tx.oncomplete=ok;tx.onerror=()=>no(tx.error)});db.close()}""",{"owner":account(p),"chat":chat,"body":legacy_pending})
    p.reload();row(p,"First Peer",True).click()
    expect(secure_body(q,legacy_pending)).to_be_visible(timeout=20000)
    assert not any(legacy_pending in x for x in posts)
    upgraded=next(m for m in api(p,f"chats/{chat}/messages") if m["clientId"]=="legacy-pending-7239")
    assert upgraded["secure"] and upgraded["body"]==""
    # First contact is only provisional. A strict conversation cannot silently
    # reuse a provisional pin as independently verified.
    strict=post(p,"chats",{"kind":"group","title":"Strict Identity Test","members":[account(q)],"encrypted":True},201)["id"]
    p.locator(".chat-row").filter(has_text="Strict Identity Test").click()
    expect(p.get_by_text("New or changed device · verify identity before sending")).to_be_visible(timeout=15000)
    send(p,"Strict must block provisional identity")
    expect(p.get_by_role("dialog",name="Verify chat devices")).to_be_visible(timeout=15000)
    p.get_by_role("dialog",name="Verify chat devices").get_by_role("button",name="Close",exact=True).click()
    assert api(p,f"chats/{strict}/messages")==[]
    row(p,"First Peer",True).click()
    # Actual default new group creation should have encrypted + provisional policy.
    new_chat(p,"First Peer","Auto Group")
    group=next(x for x in api(p,"chats") if x["title"]=="Auto Group")["id"]
    assert api(p,f"chats/{group}/devices")["firstContact"]
    expect(p.get_by_text("Encrypted · identity not independently verified")).to_be_visible(timeout=15000)
    # A second browser automatically enrolls at password sign-in, and a
    # default chat automatically accepts the new device provisionally.
    c3=browser.new_context();r=c3.new_page();r.goto(URL)
    r.get_by_label("Username").fill("firstpeer");r.get_by_label("Password",exact=True).fill(PW)
    r.get_by_role("button",name="Sign in",exact=True).click()
    expect(r.get_by_role("heading",name="Messages")).to_be_visible(timeout=15000)
    assert len(identity(r))==2 and all(d["active"] for d in identity(r))
    extra=next(x for x in identity(r) if x["id"]!=q_device)
    post(r,"crypto/devices/"+extra["id"]+"/rename",{"label":"Second Browser"})
    row(p,"First Peer",True).click()
    row(r,"First Owner",True).click()
    expect(p.get_by_text("Encrypted · identity not independently verified",exact=True)).to_be_visible(timeout=15000)
    send(p,"Automatic second browser message")
    expect(secure_body(q,"Automatic second browser message")).to_be_visible(timeout=20000)
    expect(secure_body(r,"Automatic second browser message")).to_be_visible(timeout=20000)
    send(r,"Second browser automatic reply")
    expect(secure_body(p,"Second browser automatic reply")).to_be_visible(timeout=20000)
    expect(secure_body(q,"Second browser automatic reply")).to_be_visible(timeout=20000)
    # Same policy in a group: real two-way ciphertext, no user verification.
    p.locator(".chat-row").filter(has_text="Auto Group").click()
    r.locator(".chat-row").filter(has_text="Auto Group").click()
    expect(p.get_by_text("Encrypted · identity not independently verified",exact=True)).to_be_visible(timeout=15000)
    send(p,"Automatic encrypted group message")
    expect(secure_body(r,"Automatic encrypted group message")).to_be_visible(timeout=20000)
    send(r,"Automatic encrypted group reply")
    expect(secure_body(p,"Automatic encrypted group reply")).to_be_visible(timeout=20000)
    r.get_by_role("button",name="Settings",exact=True).first.click()
    r.get_by_role("tab",name="Privacy & security",exact=True).click()
    r.get_by_role("button",name="Encrypted devices",exact=True).click()
    d=r.get_by_role("dialog",name="Encrypted devices")
    expect(d.locator("[data-current-fingerprint]")).to_be_visible(timeout=15000)
    fp=d.locator("[data-current-fingerprint]").inner_text()
    d.get_by_role("button",name="Show my QR code").click()
    qr = d.locator(".device-qr-code").screenshot()
    d.get_by_role("button",name="Close",exact=True).click()
    row(p,"First Peer",True).click()
    p.get_by_role("button",name="Security",exact=True).click()
    verify=p.get_by_role("dialog",name="Verify chat devices")
    expect(verify).to_be_visible(timeout=15000)
    old=verify.locator(".crypto-device").filter(has_text="First Peer").filter(has_not_text="Second Browser")
    expect(old.locator(".admin-badge")).to_have_text("Automatically trusted · identity not verified")
    extra_card=verify.locator(".crypto-device").filter(has_text="Second Browser")
    expect(extra_card.locator(".admin-badge")).to_have_text("Automatically trusted · identity not verified")
    old.get_by_role("button",name="Verify fingerprint").click()
    old.get_by_label("Read QR from a photo").set_input_files({"name":"wrong-device.png","mimeType":"image/png","buffer":qr})
    expect(old.get_by_role("status")).to_have_text("This QR does not match the selected device and server.",timeout=10000)
    expect(old.get_by_label("Fingerprint confirmed independently")).to_have_value("")
    expect(old.get_by_role("button",name="Verify fingerprint").last).to_be_disabled()
    extra_card.get_by_role("button",name="Verify fingerprint").click()
    # A photo of the actual other device's public QR is processed locally;
    # even matching QR cannot verify until independently confirmed.
    extra_card.get_by_label("Read QR from a photo").set_input_files({"name":"peer.png","mimeType":"image/png","buffer":qr})
    expect(extra_card.get_by_label("Fingerprint confirmed independently")).to_have_value(re.sub(r"\s", "", fp),timeout=10000)
    expect(extra_card.get_by_role("button",name="Verify fingerprint").last).to_be_disabled()
    extra_card.get_by_label("I compared the fingerprint with the person's actual device through an independent trusted channel.").check()
    extra_card.get_by_role("button",name="Verify fingerprint").last.click()
    expect(extra_card.locator(".admin-badge")).to_have_text("Verified",timeout=10000)
    verify.get_by_role("button",name="Close",exact=True).click()
    send(p,"Authorized additional device")
    expect(secure_body(q,"Authorized additional device")).to_be_visible(timeout=20000)
    # A truly unseen contact with multiple already active devices must not
    # force manual verification to start messaging. Both recipients decrypt.
    fresh_context=browser.new_context();fresh=fresh_context.new_page()
    setup(fresh,"freshpeer","Fresh Peer",post(p,"invites",{},201)["token"])
    new_id=post(fresh,"chats",{"kind":"direct","members":[account(q)]},201)["id"]
    row(fresh,"First Peer",True).click()
    expect(fresh.get_by_text("Encrypted · identity not independently verified")).to_be_visible(timeout=15000)
    fresh_marker="First contact two active devices"
    send(fresh,fresh_marker)
    q.get_by_role("button",name="Back",exact=True).click()
    # Three profiles can read the same new chat at once. Simulate an actual
    # transient crypto-slot 429 once; the reader must recover automatically
    # without a manual Open button or any weakened server security limit.
    busy_read=[]
    def transient_busy(route):
        if not busy_read:
            busy_read.append(True)
            route.fulfill(status=429,headers={"Retry-After":"1"},json={"error":"try_again"})
        else:
            route.continue_()
    r.route("**/api/v1/chats/"+new_id+"/encrypted/*",transient_busy)
    row(q,"Fresh Peer",True).click();row(r,"Fresh Peer",True).click()
    expect(secure_body(q,fresh_marker)).to_be_visible(timeout=20000)
    expect(secure_body(r,fresh_marker)).to_be_visible(timeout=20000)
    assert busy_read, "did not test automatic retry"
    r.unroute_all(behavior="wait")
    assert len(api(fresh,f"chats/{new_id}/messages"))==1
    # Existing direct created under strict policy still opens its own room.
    # The explicit action creates a separate automatic one, retaining old policy.
    strict_direct=post(fresh,"chats",{"kind":"direct","members":[account(p)],"encrypted":True},201)["id"]
    row(fresh,"First Owner",True).click()
    expect(fresh.get_by_text("New or changed device · verify identity before sending")).to_be_visible(timeout=15000)
    fresh.once("dialog",lambda d:d.accept())
    fresh.get_by_role("button",name="Use automatic first-contact chat").click()
    expect(fresh.get_by_text("Encrypted · identity not independently verified")).to_be_visible(timeout=15000)
    assert not api(fresh,f"chats/{strict_direct}/devices")["firstContact"]
    new_auto=post(fresh,"chats",{"kind":"direct","members":[account(p)]})["id"]
    assert new_auto!=strict_direct and api(fresh,f"chats/{new_auto}/devices")["firstContact"]
    expect(row(fresh,"First Owner",True)).to_have_count(2)
    expect(row(fresh,"First Owner",True).filter(has_text="Strict identity")).to_have_count(1)
    expect(row(fresh,"First Owner",True).filter(has_not_text="Strict identity")).to_have_count(1)
    row(p,"First Peer",True).click()
    # Changed key material under a previously pinned ID must not be re-pinned.
    devices=api(p,f"chats/{chat}/devices")["devices"]
    alternate=next(x for x in devices if x["id"]==extra["id"])["signing"]
    def change_key(route):
        response=route.fetch();data=response.json()
        for d in data["devices"]:
            if d["id"]==q_device:d["signing"]=alternate
        route.fulfill(response=response,json=data)
    regex=re.compile("/api/v1/chats/"+chat+"/devices$")
    p.route(regex,change_key)
    count=len(posts)
    send(p,"Must not send after changed key")
    expect(p.get_by_role("dialog",name="Verify chat devices")).to_be_visible(timeout=15000)
    assert len(posts)==count
    p.unroute_all(behavior="wait")
    d=p.get_by_role("dialog",name="Verify chat devices")
    d.get_by_role("button",name="Refresh",exact=True).click()
    old=d.locator(".crypto-device").filter(has_text="First Peer").filter(has_not_text="Second Browser")
    expect(old.locator(".admin-badge")).to_have_text("Automatically trusted · identity not verified",timeout=10000)
    old.get_by_role("button",name="Forget verification").click()
    expect(old.locator(".admin-badge")).to_have_text("Not verified",timeout=10000)
    d.get_by_role("button",name="Refresh",exact=True).click()
    expect(old.locator(".admin-badge")).to_have_text("Not verified",timeout=10000)
    d.get_by_role("button",name="Close",exact=True).click()
    count=len(posts)
    send(p,"Must not repin forgotten identity")
    expect(p.get_by_role("dialog",name="Verify chat devices")).to_be_visible(timeout=15000)
    assert len(posts)==count
    p.get_by_role("dialog",name="Verify chat devices").get_by_role("button",name="Close",exact=True).click()

    # An existing authenticated session without an enrolled device is
    # never silently bypassed or converted to plaintext.
    c4=browser.new_context()
    invite=post(p,"invites",{},201)["token"]
    registered=c4.request.post(URL+"/api/v1/register",data={"username":"latepeer","name":"Late Peer","password":PW,"token":invite},headers=headers)
    assert registered.ok
    lateid=registered.json()["id"]
    late=post(p,"chats",{"kind":"direct","members":[lateid]},201)["id"]
    row(p,"Late Peer",True).click()
    expect(p.get_by_text("Waiting for recipients to set up encryption")).to_be_visible(timeout=15000)
    count=len(posts)
    send(p,"Waiting chat must not send plaintext")
    expect(p.get_by_role("dialog",name="Verify chat devices")).to_be_visible(timeout=15000)
    assert len(posts)==count
    p.get_by_role("dialog",name="Verify chat devices").get_by_role("button",name="Close",exact=True).click()
    late_page=c4.new_page();late_page.goto(URL);row(late_page,"First Owner",True).click()
    expect(late_page.get_by_text("Set up encryption on this device",exact=True).first).to_be_visible(timeout=10000)
    # First actual password login now provisions the first device.
    c5=browser.new_context();f=c5.new_page();f.goto(URL)
    f.get_by_label("Username").fill("latepeer");f.get_by_label("Password",exact=True).fill(PW)
    f.get_by_role("button",name="Sign in",exact=True).click()
    expect(f.get_by_role("heading",name="Messages")).to_be_visible(timeout=15000)
    assert len(identity(f))==1 and identity(f)[0]["active"]
    row(f,"First Owner",True).click()
    expect(p.get_by_text("Encrypted · identity not independently verified",exact=True)).to_be_visible(timeout=15000)
    send(p,"Late peer joined successfully")
    expect(secure_body(f,"Late peer joined successfully")).to_be_visible(timeout=20000)
    # Existing signed-in, never-enrolled browser can enable encryption with
    # one password confirmation directly from the chat instead of settings.
    c6=browser.new_context()
    registered=c6.request.post(URL+"/api/v1/register",data={"username":"quickpeer","name":"Quick Peer","password":PW,"token":post(p,"invites",{},201)["token"]},headers=headers)
    assert registered.ok
    post(p,"chats",{"kind":"direct","members":[registered.json()["id"]]},201)
    quick=c6.new_page();quick.goto(URL);row(quick,"First Owner",True).click()
    quick.get_by_role("button",name="Set up encryption on this device").click()
    quick_dialog=quick.get_by_role("dialog",name="Verify chat devices")
    expect(quick_dialog.get_by_label("Device name")).not_to_be_visible()
    quick_dialog.get_by_label("Confirm account password").fill(PW)
    quick_dialog.get_by_role("button",name="Enable encrypted messaging").click()
    expect(quick_dialog).not_to_be_visible(timeout=15000)
    expect(quick.get_by_text("Encrypted · identity not independently verified")).to_be_visible(timeout=15000)
    send(quick,"Quick setup encrypted message")
    row(p,"Quick Peer",True).click()
    expect(secure_body(p,"Quick setup encrypted message")).to_be_visible(timeout=20000)
    assert not errors,errors
    browser.close()
    print("PASS: required encryption, automatic multi-device enrollment and group messaging; optional identity verification, strict and changed/forgotten keys refuse downgrade.")
