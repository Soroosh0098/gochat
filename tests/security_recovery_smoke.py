"""Disposable local GoChat only: key backup, independent verification, and
signed historical audience tests through actual WebCrypto and HTTP."""
import json
import os
import re
import subprocess
from pathlib import Path
from playwright.sync_api import sync_playwright, expect

URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8788")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith(("http://localhost:","http://127.0.0.1:")):
    raise SystemExit("Local test instances only")
OWNER_PW="a disposable owner password"
PEER_PW="a disposable peer password"
RECOVERY="local only recovery passphrase 416283"
OTHER="incorrect recovery password 192837"
INDEPENDENT="I compared the fingerprint with the person's actual device through an independent trusted channel."

def settings(page):
    page.get_by_role("button",name="Settings",exact=True).first.click()
    page.get_by_role("tab",name="Privacy & security",exact=True).click()
    page.get_by_role("button",name="Encrypted devices",exact=True).click()
    d=page.get_by_role("dialog",name="Encrypted devices")
    expect(d).to_be_visible(timeout=15000)
    return d

def close(d):
    d.get_by_role("button",name="Close",exact=True).click()

def login(page,username,password):
    page.goto(URL)
    expect(page.get_by_role("heading",name="Welcome back")).to_be_visible(timeout=15000)
    page.get_by_label("Username").fill(username)
    page.get_by_label("Password",exact=True).fill(password)
    page.get_by_text("Advanced identity verification").click()
    page.get_by_label("Set up encryption manually (advanced recovery options)").check()
    page.get_by_role("button",name="Sign in",exact=True).click()
    expect(page.get_by_role("heading",name="Messages")).to_be_visible(timeout=15000)

def current_fp(d):
    f=d.locator("[data-current-fingerprint]")
    expect(f).to_be_visible(timeout=15000)
    return f.inner_text()

def verify(page,peer,fp,already_open=False):
    if not already_open:
        page.get_by_role("button",name="Verify devices",exact=True).first.click()
    d=page.get_by_role("dialog",name="Verify chat devices")
    card=d.locator(".crypto-device").filter(has_text=peer)
    expect(card).to_be_visible(timeout=15000)
    expect(card.get_by_text("Unverified fingerprint is not displayed here.",exact=False)).to_be_visible()
    expect(card.get_by_role("button",name="Copy fingerprint")).to_have_count(0)
    card.get_by_role("button",name="Verify fingerprint").click()
    card.get_by_label("Fingerprint confirmed independently").fill(fp)
    expect(card.get_by_role("button",name="Verify fingerprint").last).to_be_disabled()
    card.get_by_label(INDEPENDENT).check()
    card.get_by_role("button",name="Verify fingerprint").last.click()
    expect(card.locator(".admin-badge")).to_have_text("Verified",timeout=10000)
    close(d)

def restore(d,data,password,error=None):
    d.get_by_label("Local encrypted recovery file").set_input_files({
        "name":"device.json","mimeType":"application/json","buffer":data})
    d.get_by_label("Passphrase for the recovery file").fill(password)
    d.get_by_label("I understand this restores the same device identity.").check()
    d.get_by_role("button",name="Restore this device identity").click()
    if error:
        expect(d.get_by_text(error,exact=True)).to_be_visible(timeout=20000)
        expect(d.locator("[data-current-fingerprint]")).to_have_count(0)
    else:
        return current_fp(d)

def idb_identity(page,account):
    return page.evaluate("""async account=>{const db=await new Promise((ok,no)=>{const r=indexedDB.open('gochat-device-crypto-v1',1);r.onsuccess=()=>ok(r.result);r.onerror=no});
      const key=await new Promise((ok,no)=>{const r=db.transaction('identity').objectStore('identity').get(account);r.onsuccess=()=>ok(r.result);r.onerror=no});db.close();
      if(!key)return null;
      return {id:key.id,ownerId:key.ownerId,extractable:key.encryptionPrivate.extractable||key.signingPrivate.extractable,
      backup:key.recovery||null,hasPlainPrivate:key.encryptionPrivate.d!==undefined||key.signingPrivate.d!==undefined};}""",account)

def migrate_to_legacy_pin_and_identity(page,account,peer_device):
    page.evaluate("""async ([account,peer])=>{
      const db=await new Promise((ok,no)=>{const r=indexedDB.open('gochat-device-crypto-v1',1);r.onsuccess=()=>ok(r.result);r.onerror=no});
      await new Promise((ok,no)=>{const tx=db.transaction(['identity','pins'],'readwrite');
      const identities=tx.objectStore('identity'),keys=identities.get(account);
      keys.onsuccess=()=>{const v=keys.result;delete v.ownerId;identities.put(v,account);};
      const pins=tx.objectStore('pins'),pin=pins.get([account,peer]);
      pin.onsuccess=()=>{const v=pin.result;delete v.peerUserId;pins.put(v);};
      tx.oncomplete=ok;tx.onerror=no;});db.close();
    }""",[account,peer_device])

def legacy_v1_message(page,chatid,backup,account,device,body):
    # Reconstruct a real legacy wire payload with the pre-v1.5 JOSE format.
    # Only disposable test keys are opened in memory by this test fixture.
    roster=page.request.get(URL+"/api/v1/chats/"+chatid+"/devices").json()["devices"]
    js="""
      import {CompactSign,GeneralEncrypt,importJWK} from 'jose';
      import {readFileSync} from 'node:fs';
      const x=JSON.parse(readFileSync(0,'utf-8')), b=x.backup;
      const bytes=v=>Buffer.from(v,'base64url'), te=new TextEncoder();
      const base=await crypto.subtle.importKey('raw',te.encode(x.password),'PBKDF2',false,['deriveKey']);
      const key=await crypto.subtle.deriveKey({name:'PBKDF2',hash:'SHA-256',salt:bytes(b.salt),iterations:600000},base,{name:'AES-GCM',length:256},false,['decrypt']);
      const clear=await crypto.subtle.decrypt({name:'AES-GCM',iv:bytes(b.iv),additionalData:te.encode(JSON.stringify(['gochat-device-recovery',1,x.origin,x.account])),tagLength:128},key,bytes(b.ciphertext));
      const keys=JSON.parse(new TextDecoder().decode(clear));
      const signing=await importJWK(keys.signing,'ES256');
      const clientId='legacy-no-audience-00615380';
      const payload={v:1,chat:x.chatid,senderId:x.account,senderDeviceId:x.device,clientId,replyTo:0,body:x.body};
      const signed=await new CompactSign(te.encode(JSON.stringify(payload))).setProtectedHeader({alg:'ES256',typ:'gochat+jws'}).sign(signing);
      const jwe=new GeneralEncrypt(te.encode(signed)).setProtectedHeader({enc:'A256GCM',typ:'gochat+jwe'});
      for(const d of x.roster.filter(d=>d.active))jwe.addRecipient(await importJWK(d.encryption,'ECDH-ES+A256KW')).setUnprotectedHeader({alg:'ECDH-ES+A256KW',kid:d.id});
      console.log(JSON.stringify({clientId,senderDeviceId:x.device,envelope:await jwe.encrypt()}));
    """
    result=subprocess.run(["node","--input-type=module","-e",js],cwd=Path(__file__).resolve().parent.parent/"web",check=True, text=True,capture_output=True,
        input=json.dumps(dict(roster=roster,backup=backup,password=RECOVERY,origin=URL,chatid=chatid,account=account,device=device,body=body)))
    sent=page.request.post(URL+"/api/v1/chats/"+chatid+"/encrypted",data=json.loads(result.stdout),headers={"Origin":URL})
    assert sent.status==200,sent.text()

with sync_playwright() as pw:
    launch={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"): launch["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**launch)
    original=browser.new_context()
    peer=browser.new_context()
    p=original.new_page()
    posts=[]
    p.on("request",lambda r:posts.append(r.post_data or "") if r.method=="POST" else None)
    p.goto(URL)
    expect(p.get_by_role("heading",name="Set up GoChat")).to_be_visible(timeout=15000)
    p.get_by_label("Display name").fill("Recovery Owner")
    p.get_by_label("Username").fill("recoveryowner")
    p.get_by_label("Password",exact=True).fill(OWNER_PW)
    p.get_by_label("Setup token").fill(TOKEN)
    p.get_by_text("Advanced identity verification").click()
    p.get_by_label("Set up encryption manually (advanced recovery options)").check()
    p.get_by_role("button",name="Create account").click()
    expect(p.get_by_role("heading",name="Messages")).to_be_visible()
    ownerid=p.request.get(URL+"/api/v1/me").json()["id"]
    d=settings(p)
    d.get_by_label("Device name").fill("Recoverable browser")
    d.get_by_label("Create a password-protected recovery file").check()
    d.get_by_label("Recovery passphrase",exact=True).fill(RECOVERY)
    d.get_by_label("Repeat recovery passphrase").fill(RECOVERY)
    d.get_by_label("Confirm account password").fill(OWNER_PW)
    d.get_by_role("button",name="Create keys on this device").click()
    ownerfp=current_fp(d)
    with p.expect_download() as downloaded:
        d.get_by_role("button",name="Download recovery file").click()
    backup=Path(downloaded.value.path()).read_bytes()
    obj=json.loads(backup)
    assert set(obj)=={"type","version","kdf","iterations","cipher","salt","iv","ciphertext"}
    assert obj["version"]==1 and obj["iterations"]==600000 and obj["cipher"]=="A256GCM"
    assert RECOVERY.encode() not in backup and ownerid.encode() not in backup and ownerfp.encode() not in backup
    assert all(RECOVERY not in post for post in posts), "Recovery passphrase went to network"
    state=idb_identity(p,ownerid)
    assert state and not state["extractable"] and not state["hasPlainPrivate"] and state["backup"]==obj
    ownerdevice=state["id"]
    close(d)
    p.get_by_role("button",name="Settings",exact=True).first.click()
    p.get_by_role("tab",name="Server & invites",exact=True).click()
    p.get_by_role("button",name="Create invitation").click()
    token=p.get_by_role("textbox",name="Invitation token").input_value(timeout=10000)
    p.get_by_role("button",name="Cancel",exact=True).click()

    q=peer.new_page()
    q.goto(URL)
    q.get_by_role("button",name="Have an invitation?").click()
    q.get_by_label("Display name").fill("Recovery Peer")
    q.get_by_label("Username").fill("recoverypeer")
    q.get_by_label("Password",exact=True).fill(PEER_PW)
    q.get_by_label("Invitation token").fill(token)
    q.get_by_text("Advanced identity verification").click()
    q.get_by_label("Set up encryption manually (advanced recovery options)").check()
    q.get_by_role("button",name="Create account").click()
    expect(q.get_by_role("heading",name="Messages")).to_be_visible()
    peerid=q.request.get(URL+"/api/v1/me").json()["id"]
    d=settings(q)
    # Scope binding rejects even a correct passphrase in another logged-in account.
    restore(d,backup,RECOVERY,"Could not unlock this file. Check the passphrase, account and server address.")
    assert idb_identity(q,peerid) is None
    d.get_by_label("Device name").fill("Peer Browser")
    d.get_by_label("Confirm account password").fill(PEER_PW)
    d.get_by_role("button",name="Create keys on this device").click()
    peerfp=current_fp(d)
    assert idb_identity(q,peerid)["backup"] is None
    expect(d.get_by_text("These existing private keys cannot be exported.",exact=False)).to_be_visible()
    close(d)
    peerdevice=idb_identity(q,peerid)["id"]

    p.get_by_role("button",name="Start a conversation").click()
    p.get_by_role("dialog").get_by_text("Advanced identity verification").click()
    p.get_by_role("dialog").get_by_label("Identity verification").select_option("strict")
    p.get_by_role("dialog").get_by_role("button",name="Recovery Peer").click()
    p.get_by_role("button",name="Create conversation (1)").click()
    expect(p.get_by_role("textbox",name="Write a message…")).to_be_visible()
    row=".chat-row:has(.chat-lock)"
    expect(q.locator(row)).to_have_count(1,timeout=20000)
    q.locator(row).click()
    verify(p,"Recovery Peer",peerfp)
    verify(q,"Recovery Owner",ownerfp)
    marker="Recovery historical message 82610"
    p.get_by_role("textbox",name="Write a message…").fill(marker)
    p.get_by_role("button",name="Send",exact=True).click()
    expect(q.locator(".secure-clear").filter(has_text=marker)).to_be_visible(timeout=20000)
    reply="Peer historical message 54541"
    q.get_by_role("textbox",name="Write a message…").fill(reply)
    q.get_by_role("button",name="Send",exact=True).click()
    expect(p.locator(".secure-clear").filter(has_text=reply)).to_be_visible(timeout=20000)
    chatid=next(c["id"] for c in p.request.get(URL+"/api/v1/chats").json() if c.get("encrypted"))
    messages=q.request.get(URL+"/api/v1/chats/"+chatid+"/messages").json()
    sent=next(m for m in messages if m.get("senderDeviceId")==ownerdevice)
    cipher=URL+"/api/v1/chats/"+chatid+"/encrypted/"+str(sent["id"])

    # Legacy IDB migration: old private CryptoKeys still work, but old
    # fingerprint pins lacked peer account binding and must be reconfirmed.
    migrate_to_legacy_pin_and_identity(q,peerid,ownerdevice)
    q.reload();q.locator(row).click()
    expect(q.locator(".secure-clear").filter(has_text=marker)).to_have_count(0)
    verify(q,"Recovery Owner",ownerfp)
    expect(q.locator(".secure-clear").filter(has_text=marker)).to_be_visible(timeout=20000)
    assert idb_identity(q,peerid)["id"]==peerdevice

    # A recipient's own JWE wrapper and GCM ciphertext stay untouched.
    # Altering only some other envelope recipient would decrypt under JOSE,
    # but must now fail the authenticated historical audience comparison.
    def tamper_audience(route):
        response=route.fetch()
        packet=response.json()
        other=next(a for a in packet["recipients"] if a["header"]["kid"]!=peerdevice)
        other["header"]["kid"]="forged-recipient-device-123456"
        route.fulfill(response=response,json=packet)
    q.route(cipher,tamper_audience)
    q.reload();q.locator(row).click()
    expect(q.locator(".secure-locked").filter(has_text="The encrypted message failed authentication.")).to_be_visible(timeout=20000)
    expect(q.locator(".secure-clear").filter(has_text=marker)).to_have_count(0)
    q.unroute(cipher,tamper_audience)
    q.reload();q.locator(row).click()
    expect(q.locator(".secure-clear").filter(has_text=marker)).to_be_visible(timeout=20000)

    legacy_marker="Legacy v1 absent audience message 81015"
    legacy_v1_message(p,chatid,obj,ownerid,ownerdevice,legacy_marker)
    q.reload();q.locator(row).click()
    expect(q.locator(".secure-clear").filter(has_text=legacy_marker)).to_be_visible(timeout=20000)

    # Restore a lost device onto a separate browser profile. Failed restores
    # must not create/replace any IndexedDB keys.
    recovered=browser.new_context()
    r=recovered.new_page()
    login(r,"recoveryowner",OWNER_PW)
    d=settings(r)
    restore(d,backup,OTHER,"Could not unlock this file. Check the passphrase, account and server address.")
    tamper=dict(obj);tamper["ciphertext"]=("A" if tamper["ciphertext"][0]!="A" else "B")+tamper["ciphertext"][1:]
    restore(d,json.dumps(tamper).encode(),RECOVERY,"Could not unlock this file. Check the passphrase, account and server address.")
    malformed=dict(obj);malformed["iterations"]=999999999
    restore(d,json.dumps(malformed).encode(),RECOVERY,"Invalid or unsupported recovery file.")
    assert idb_identity(r,ownerid) is None
    assert restore(d,backup,RECOVERY)==ownerfp
    assert idb_identity(r,ownerid)["id"]==ownerdevice
    assert not idb_identity(r,ownerid)["extractable"]
    expect(d.get_by_text("Restore a recovery file",exact=True)).to_have_count(0)
    close(d)
    r.locator(row).click()
    # Self-signed historical message must decrypt with recovered keys, peers
    # deliberately require independent re-verification on the new browser.
    expect(r.locator(".secure-clear").filter(has_text=marker)).to_be_visible(timeout=20000)
    expect(r.locator(".secure-clear").filter(has_text=legacy_marker)).to_be_visible(timeout=20000)
    verify(r,"Recovery Peer",peerfp)
    expect(r.locator(".secure-clear").filter(has_text=reply)).to_be_visible(timeout=20000)
    r.get_by_role("textbox",name="Write a message…").fill("Restored identity can sign")
    r.get_by_role("button",name="Send",exact=True).click()
    expect(q.locator(".secure-clear").filter(has_text="Restored identity can sign")).to_be_visible(timeout=20000)
    # Revoked identity cannot be restored as active.
    revoke=p.request.post(URL+"/api/v1/crypto/devices/"+ownerdevice+"/revoke",
        data={"confirm":True,"password":OWNER_PW},headers={"Origin":URL})
    assert revoke.status==200,revoke.text()
    another=browser.new_context();z=another.new_page();login(z,"recoveryowner",OWNER_PW)
    d=settings(z)
    restore(d,backup,RECOVERY,"The backup does not match an active registered device on this account.")
    assert idb_identity(z,ownerid) is None
    print("PASS local key recovery: authenticated encrypted backup, scope/wrong-passphrase/tamper/KDF rejection, non-extractable restored keys, peer-bound pin migration, signed audience tamper, legacy v1 messages, real historical decryption, continued signing and revoked-identity denial")
    browser.close()
