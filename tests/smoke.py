"""Run against a fresh disposable GoChat instance; never use a real server."""
import os
import json
from pathlib import Path
import base64
import time
from playwright.sync_api import sync_playwright, expect
URL = os.environ.get("GOCHAT_TEST_URL", "http://localhost:8788")
TOKEN = os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith("http://localhost:") and not URL.startswith("http://127.0.0.1:"):
    raise SystemExit("Local test instances only")
def wait_until(check, timeout=15):
    until = time.monotonic() + timeout
    while time.monotonic() < until:
        if check():
            return
        time.sleep(0.1)
    assert check(), "Browser readiness condition did not become true"

with sync_playwright() as pw:
    launch = {"args": ["--no-sandbox", "--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"]}
    if os.environ.get("CHROMIUM_PATH"):
        launch["executable_path"] = os.environ["CHROMIUM_PATH"]
    browser = pw.chromium.launch(**launch)
    owner = browser.new_context(viewport={"width": 1440, "height": 900})
    member = browser.new_context(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True)
    p = owner.new_page()
    errors = []
    p.on("pageerror", lambda e: errors.append(str(e)))
    p.goto(URL)
    expect(p.get_by_role("heading", name="Set up GoChat")).to_be_visible(timeout=15000)
    p.get_by_label("Display name").fill("Test Owner")
    p.get_by_label("Username").fill("testowner")
    p.get_by_label("Password", exact=True).fill("a disposable test password")
    p.get_by_label("Setup token").fill(TOKEN)
    p.get_by_role("button", name="Create account").click()
    expect(p.get_by_role("heading", name="Messages")).to_be_visible()
    p.get_by_role("button", name="Settings", exact=True).first.click()
    expect(p.get_by_role("dialog")).to_be_visible()
    p.get_by_role("tab",name="Server & invites",exact=True).click()
    p.get_by_role("button",name="Create invitation").click()
    expect(p.get_by_role("textbox",name="Invitation token")).to_have_value(__import__("re").compile(r"^.{40,}$"))
    token = p.get_by_role("textbox", name="Invitation token").input_value()
    p.get_by_role("button", name="Cancel", exact=True).click()
    q = member.new_page()
    q.on("pageerror", lambda e: errors.append(str(e)))
    q.goto(URL)
    expect(q.get_by_role("heading", name="Welcome back")).to_be_visible()
    q.get_by_role("button", name="Have an invitation?").click()
    q.get_by_label("Display name").fill("Test Member")
    q.get_by_label("Username").fill("testmember")
    q.get_by_label("Password", exact=True).fill("a different test password")
    q.get_by_label("Invitation token").fill(token)
    q.get_by_role("button", name="Create account").click()
    expect(q.get_by_role("heading", name="Messages")).to_be_visible()
    # Ordinary accounts cannot browse or search the global directory; exact user IDs work.
    owner_id = p.request.get(URL+"/api/v1/me").json()["id"]
    assert q.request.get(URL+"/api/v1/users?q=").json() == []
    assert q.request.get(URL+"/api/v1/users?q=testowner").json() == []
    q.get_by_role("button", name="Settings", exact=True).last.click()
    expect(q.get_by_role("textbox",name="Your unique user ID")).to_have_value(q.request.get(URL+"/api/v1/me").json()["id"])
    q.get_by_role("button", name="Cancel", exact=True).click()
    q.get_by_role("button", name="New chat", exact=True).last.click()
    field = q.get_by_role("textbox", name="Enter the complete user ID")
    field.fill("testowner")
    expect(q.get_by_role("dialog").locator(".person")).to_have_count(0)
    field.fill(owner_id)
    expect(q.get_by_role("dialog").get_by_role("button",name="Test Owner")).to_be_visible()
    q.get_by_role("button", name="Cancel", exact=True).click()
    p.get_by_role("button", name="Start a conversation").click()
    p.get_by_role("button", name="Test Member").click()
    p.get_by_role("button", name="Create conversation (1)").click()
    expect(p.get_by_role("textbox", name="Write a message…")).to_be_visible()
    p.get_by_role("textbox", name="Write a message…").fill("سلام از گوچت")
    p.get_by_role("button",name="Send",exact=True).click()
    expect(p.get_by_text("سلام از گوچت", exact=True).last).to_be_visible()
    expect(q.get_by_role("button",name=__import__("re").compile("Test Owner"))).to_be_visible(timeout=20000)
    q.get_by_role("button",name=__import__("re").compile("Test Owner")).click()
    expect(q.get_by_text("سلام از گوچت",exact=True).last).to_be_visible()
    # Simulate the visual viewport shrinking on a phone when browser chrome/keyboard appears.
    q.set_viewport_size({"width":390,"height":480})
    wait_until(lambda: q.locator(".composer").evaluate("e => e.getBoundingClientRect().bottom <= window.visualViewport.height + 2"))
    q.set_viewport_size({"width":390,"height":844})
    q.get_by_role("textbox",name="Write a message…").fill("Hello back!")
    q.get_by_role("button",name="Send",exact=True).click()
    expect(p.get_by_text("Hello back!",exact=True).last).to_be_visible(timeout=20000)
    # Exercise core messaging actions across two authenticated devices.
    msg = p.locator(".message").filter(has_text="سلام از گوچت").first
    expect(msg.get_by_label("Read by all recipients")).to_be_visible(timeout=20000)
    msg.get_by_role("button", name="Message actions").click()
    # Plaintext-only mutations must not silently leak a protected message.
    expect(msg.get_by_role("button", name="Edit message", exact=True)).to_have_count(0)
    expect(msg.get_by_role("button", name="👍", exact=True)).to_have_count(0)
    incoming = q.locator(".message").filter(has_text="سلام از گوچت").first
    incoming.get_by_role("button", name="Message actions").click()
    assert q.evaluate("document.documentElement.scrollWidth <= innerWidth"), "message menu overflow"
    incoming.get_by_role("button", name="Reply", exact=True).click()
    q.get_by_role("textbox", name="Write a message…").fill("A linked reply")
    q.get_by_role("button", name="Send", exact=True).click()
    linked = p.locator(".message").filter(has_text="A linked reply")
    expect(linked).to_be_visible(timeout=20000)
    # Reply metadata never reveals the referenced cleartext.
    expect(linked.locator(".quoted")).not_to_contain_text("سلام از گوچت")
    p.get_by_role("button", name="Search messages", exact=True).click()
    p.get_by_role("textbox", name="Search this conversation").fill("linked reply")
    expect(p.locator(".search-result")).to_contain_text("A linked reply")
    p.get_by_role("button", name="Cancel", exact=True).click()
    msg = p.locator(".message").filter(has_text="سلام از گوچت").first
    if not msg.get_by_role("button", name="Delete message", exact=True).count():
        msg.get_by_role("button", name="Message actions").click()
    msg.get_by_role("button", name="Delete message", exact=True).click()
    msg.get_by_role("button", name="Delete message", exact=True).last.click()
    expect(q.locator(".deleted-message")).to_contain_text("Message deleted",timeout=20000)
    p.get_by_role("button",name="More chat options",exact=True).click()
    p.get_by_role("button", name="Chat members", exact=True).click()
    expect(p.get_by_role("dialog").get_by_text("Test Member",exact=True)).to_be_visible()
    p.get_by_role("button", name="Cancel", exact=True).click()
    # Attachment uploads are authenticated and rendered on both desktop and mobile.
    p.locator("input[type=file]").set_input_files({"name":"notes.txt","mimeType":"text/plain","buffer":b"gochat test file"})
    expect(p.locator(".file-preview")).to_contain_text("notes.txt")
    p.get_by_role("button",name="Send",exact=True).click()
    expect(q.locator(".file-card").filter(has_text="notes.txt")).to_be_visible(timeout=20000)
    file=q.locator(".file-card").filter(has_text="notes.txt")
    assert file.get_attribute("href").startswith("blob:")
    with q.expect_download() as downloading:
        file.click()
    assert Path(downloading.value.path()).read_bytes()==b"gochat test file"
    png=base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAACklEQVR42mP8z/C/HwAFgAI/2aRB4AAAAABJRU5ErkJggg==")
    q.locator("input[type=file]").set_input_files({"name":"tiny.png","mimeType":"image/png","buffer":png})
    q.get_by_role("button",name="Send",exact=True).click()
    expect(p.locator(".media-attachment img[alt='tiny.png']")).to_be_visible(timeout=20000)
    wait_until(lambda: p.locator(".media-attachment img[alt='tiny.png']").evaluate("e => e.naturalWidth > 0"))
    p.get_by_role("button",name="Open image tiny.png").click()
    expect(p.locator("dialog.media-lightbox[open]")).to_be_visible()
    expect(p.locator("dialog.media-lightbox img")).to_have_attribute("alt","tiny.png")
    p.get_by_role("button",name="Close preview").click()
    expect(p.locator("dialog.media-lightbox")).to_have_count(0)
    # Both the sender preview and receiving device must decode and play the
    # actual captured recording, not just show an unplayable audio tag.
    def play_media(element):
        expect(element).to_be_visible(timeout=20000)
        assert element.evaluate("async e=>{await e.play();await new Promise(r=>setTimeout(r,350));const played=e.currentTime>0 && !e.error;e.pause();return played}")
    p.get_by_role("button",name="Record voice message",exact=True).click()
    expect(p.get_by_role("button",name="Stop recording",exact=True)).to_be_visible(timeout=10000)
    p.wait_for_timeout(1400)
    p.get_by_role("button",name="Stop recording",exact=True).click()
    expect(p.locator(".file-preview audio")).to_be_visible(timeout=10000)
    play_media(p.locator(".file-preview audio"))
    p.get_by_role("button",name="Send",exact=True).click()
    q.locator(".message").last.get_by_role("button",name="Open encrypted message").click()
    voice=q.locator(".media-attachment audio")
    play_media(voice)
    voice_url=voice.get_attribute("src")
    assert voice_url.startswith("blob:")
    with q.expect_download() as audio_download:
        q.locator(".message").last.locator(".file-card").click()
    voice_bytes=Path(audio_download.value.path()).read_bytes()
    assert voice_bytes[:4]==b"RIFF" and voice_bytes[8:12]==b"WAVE"
    assert int.from_bytes(voice_bytes[24:28],"little")==24000 and int.from_bytes(voice_bytes[22:24],"little")==1
    assert len(voice_bytes)>24000 and any(voice_bytes[44:]), "empty/silent voice payload"
    # Audio sent as a normal attachment also plays in the conversation.
    q.locator("input[type=file]").set_input_files({"name":"sound.wav","mimeType":"audio/wav","buffer":voice_bytes})
    with q.expect_response(lambda r: r.request.method=="POST" and r.url.endswith("/encrypted") and r.ok) as uploaded:
        q.get_by_role("button",name="Send",exact=True).click()
    sound_id=uploaded.value.json()["id"]
    p.locator(f'[data-message-id="{sound_id}"]').get_by_role("button",name="Open encrypted message").click()
    play_media(p.locator(".media-attachment audio[aria-label='sound.wav']"))
    # Original 2-second 32×32 blue frame VP8 fixture, no third-party content.
    video_bytes=base64.b64decode("GkXfo59ChoEBQveBAULygQRC84EIQoKEd2VibUKHgQJChYECGFOAZwEAAAAAAALQEU2bdLpNu4tTq4QVSalmU6yBoU27i1OrhBZUrmtTrIHWTbuMU6uEElTDZ1OsggEjTbuMU6uEHFO7a1OsggK67AEAAAAAAABZAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAVSalmsCrXsYMPQkBNgIxMYXZmNjEuNy4xMDNXQYxMYXZmNjEuNy4xMDNEiYhAn0AAAAAAABZUrmvIrgEAAAAAAAA/14EBc8WIJl7H3mwH62acgQAitZyDdW5kiIEAhoVWX1ZQOIOBASPjg4QL68IA4JCwgSC6gSCagQJVsIRVuYEBElTDZ/tzc59jwIBnyJlFo4dFTkNPREVSRIeMTGF2ZjYxLjcuMTAzc3PWY8CLY8WIJl7H3mwH62ZnyKFFo4dFTkNPREVSRIeUTGF2YzYxLjE5LjEwMSBsaWJ2cHhnyKFFo4hEVVJBVElPTkSHkzAwOjAwOjAyLjAwMDAwMDAwMAAfQ7Z1QRHngQCjvYEAAIDQAgCdASogACAAAEcIhYWIhYSIAgICdaoD+AIIIQg9AP7/TRL//FhX8WFfxYV/8WFf/PzO7cX85gCjlYEAyACxAQAFEKwAGAAYWC/0AAhwAKOVgQGQALEBAAUQrAAYABhYL/QACHAAo5WBAlgAsQEABRCsABgAGFgv9AAIcACjlYEDIACxAQAFEKwAGAAYWC/0AAhwAKOVgQPoALEBAAUQrAAYABhYL/QACHAAo5WBBLAAsQEABRCsABgAGFgv9AAIcACjlYEFeACxAQAFEBAUYABhYL/QACHAAKOVgQZAALEBAAUQrAAYABhYL/QACHAAo5WBBwgAsQEABRCsABgAGFgv9AAIcAAcU7trkbuPs4EAt4r3gQHxggGj8IED")
    p.locator("input[type=file]").set_input_files({"name":"blue.webm","mimeType":"video/webm","buffer":video_bytes})
    expect(p.locator(".file-preview video")).to_be_visible()
    p.get_by_role("button",name="Send",exact=True).click()
    clip=q.locator(".media-attachment video[aria-label='blue.webm']")
    if q.locator(".message").last.get_by_role("button",name="Open encrypted message").count():
        q.locator(".message").last.get_by_role("button",name="Open encrypted message").click()
    play_media(clip)
    assert clip.evaluate("e=> e.videoWidth===32 && e.videoHeight===32")
    assert q.evaluate("document.documentElement.scrollWidth <= innerWidth"), "media overflow"
    # Offline failure persists across a reload and is sent only once after connection recovers.
    import re
    def fail_send(route):
        if route.request.method=="POST": route.abort()
        else: route.continue_()
    p.route(re.compile(r"/api/v1/chats/[^/]+/encrypted$"),fail_send)
    p.get_by_role("textbox",name="Write a message…").fill("Persisted unsent message")
    p.get_by_role("button",name="Send",exact=True).click()
    expect(p.locator(".pending").filter(has_text="Encrypted message queued")).to_be_visible()
    expect(p.locator(".pending").filter(has_text="Encrypted message queued").get_by_role("button",name="Discard local retry")).to_be_visible()
    p.reload()
    p.get_by_role("button",name=re.compile("Test Member")).click()
    expect(p.locator(".pending").filter(has_text="Encrypted message queued")).to_be_visible(timeout=15000)
    p.unroute(re.compile(r"/api/v1/chats/[^/]+/encrypted$"),fail_send)
    p.reload()
    p.get_by_role("button",name=re.compile("Test Member")).click()
    # The mobile reader may remain anchored above the newest message. Reopen
    # the conversation so the authenticated ciphertext is actually decrypted.
    expect(p.locator(".pending").filter(has_text="Encrypted message queued")).to_have_count(0,timeout=20000)
    q.reload()
    q.locator(".chat-row").filter(has_text="Test Owner").click()
    expect(q.locator(".message").filter(has_text="Persisted unsent message")).to_have_count(1,timeout=20000)
    # Unsealed encrypted draft is not persisted across reload (privacy).
    p.get_by_role("textbox",name="Write a message…").fill("Saved local draft")
    p.wait_for_timeout(200)
    p.reload()
    p.get_by_role("button",name=re.compile("Test Member")).click()
    expect(p.get_by_role("textbox",name="Write a message…")).to_have_value("")
    p.get_by_role("textbox",name="Write a message…").fill("")
    # Pending file bytes are preserved in IndexedDB and sent after reconnection.
    p.route(re.compile(r"/api/v1/chats/[^/]+/encrypted$"),fail_send)
    p.locator("input[type=file]").set_input_files({"name":"offline-file.txt","mimeType":"text/plain","buffer":b"durable offline file"})
    p.get_by_role("button",name="Send",exact=True).click()
    expect(p.locator(".pending").filter(has_text="Encrypted message queued").get_by_role("button",name="Discard local retry")).to_be_visible(timeout=10000)
    p.reload()
    p.get_by_role("button",name=re.compile("Test Member")).click()
    expect(p.locator(".pending").filter(has_text="Encrypted message queued")).to_be_visible(timeout=15000)
    p.unroute(re.compile(r"/api/v1/chats/[^/]+/encrypted$"),fail_send)
    p.reload()
    p.get_by_role("button",name=re.compile("Test Member")).click()
    expect(p.locator(".pending").filter(has_text="Encrypted message queued")).to_have_count(0,timeout=20000)
    q.reload()
    q.locator(".chat-row").filter(has_text="Test Owner").click()
    expect(q.locator(".file-card").filter(has_text="offline-file.txt")).to_have_count(1,timeout=20000)
    with q.expect_download() as downloading:
        q.locator(".file-card").filter(has_text="offline-file.txt").click()
    assert Path(downloading.value.path()).read_bytes()==b"durable offline file"
    # Real WebCrypto end-to-end encryption across independent browser profiles.
    def prepare_device(page, label):
        page.get_by_role("button", name="Settings", exact=True).first.click()
        page.get_by_role("tab",name="Privacy & security",exact=True).click()
        page.get_by_role("button",name="Encrypted devices",exact=True).click()
        dialog = page.get_by_role("dialog", name="Encrypted devices")
        expect(dialog.locator("[data-current-fingerprint]")).to_be_visible(timeout=15000)
        fp = dialog.locator("[data-current-fingerprint]").inner_text()
        dialog.get_by_role("button", name="Close", exact=True).click()
        return fp
    pfp = prepare_device(p, "Owner Browser")
    q.get_by_role("button", name="Back", exact=True).click()
    qfp = prepare_device(q, "Member Browser")
    p.get_by_role("button", name="New chat", exact=True).last.click()
    p.get_by_role("dialog").get_by_role("button", name="Test Member").click()
    p.get_by_role("dialog").get_by_text("Advanced identity verification").click()
    p.get_by_role("dialog").get_by_label("Identity verification").select_option("strict")
    p.get_by_role("button",name="Create conversation (1)").click()
    expect(p.get_by_role("textbox",name="Write a message…")).to_be_visible()
    strict_id=next(c["id"] for c in p.request.get(URL+"/api/v1/chats").json() if not p.request.get(URL+"/api/v1/chats/"+c["id"]+"/devices").json()["firstContact"])
    secure_row = ".chat-row:has(.strict-identity-badge)"
    auto_row = ".chat-row:not(:has(.strict-identity-badge))"
    # The new strict conversation sorts first until a message is sent.
    expect(q.locator(".chat-row")).to_have_count(2, timeout=20000)
    q.locator(secure_row).click()
    assert q.request.get(URL+"/api/v1/chats/"+strict_id+"/devices").ok

    marker = "Confidential E2EE smoke marker X928193"
    posts = []
    p.on("request", lambda r: posts.append(r.post_data or "") if r.method == "POST" and r.url.endswith("/encrypted") else None)
    p.get_by_role("textbox",name="Write a message…").fill(marker)
    p.get_by_role("button",name="Send",exact=True).click()
    dp=p.get_by_role("dialog",name="Verify chat devices")
    expect(dp).to_be_visible(timeout=15000)
    assert not posts, "Unverified recipient must block sending"
    def verify_device(page, peer, fp):
        dialog=page.get_by_role("dialog", name="Verify chat devices")
        card=dialog.locator(".crypto-device").filter(has_text=peer)
        expect(card).to_be_visible(timeout=10000)
        card.get_by_role("button",name="Verify fingerprint").click()
        card.get_by_label("Fingerprint confirmed independently").fill(fp)
        card.get_by_label("I compared the fingerprint with the person's actual device through an independent trusted channel.").check()
        card.get_by_role("button",name="Verify fingerprint").last.click()
        expect(card.locator(".admin-badge")).to_have_text("Verified")
        dialog.get_by_role("button",name="Close",exact=True).click()
    verify_device(p,"Test Member",qfp)
    q.get_by_role("button",name="Verify devices",exact=True).first.click()
    verify_device(q,"Test Owner",pfp)
    p.get_by_role("button",name="Send",exact=True).click()
    expect(q.locator(".secure-clear").filter(has_text=marker)).to_be_visible(timeout=20000)
    assert posts and marker not in posts[-1], "Plaintext in encrypted upload"
    chat_list=p.request.get(URL+"/api/v1/chats").json()
    if isinstance(chat_list, dict): chat_list=chat_list["chats"]
    cid=strict_id
    response=p.request.get(URL+"/api/v1/chats/"+cid+"/messages")
    assert response.ok and marker not in response.text(), "Plaintext metadata"
    q.locator("input[type=file]").set_input_files({"name":"secret-file.txt","mimeType":"text/plain","buffer":b"secret file bytes"})
    q.get_by_role("button",name="Send",exact=True).click()
    file=p.locator(".file-card").filter(has_text="secret-file.txt")
    expect(file).to_be_visible(timeout=20000)
    assert file.get_attribute("href").startswith("blob:")
    with p.expect_download() as downloading:
        file.click()
    assert Path(downloading.value.path()).read_bytes()==b"secret file bytes"
    assert "secret-file.txt" not in p.request.get(URL+"/api/v1/chats/"+cid+"/messages").text()
    # Encrypted voice must record, send, decrypt locally and actually play.
    q.get_by_role("button",name="Record voice message",exact=True).click()
    expect(q.get_by_role("button",name="Stop recording",exact=True)).to_be_visible(timeout=10000)
    q.wait_for_timeout(1450)
    q.get_by_role("button",name="Stop recording",exact=True).click()
    expect(q.locator(".file-preview audio")).to_be_visible(timeout=10000)
    q.get_by_role("button",name="Send",exact=True).click()
    decrypt=p.locator(".message").last.get_by_role("button",name="Open encrypted message")
    expect(decrypt).to_be_visible(timeout=20000)
    decrypt.click()
    secure_voice=p.locator(".media-attachment audio")
    play_media(secure_voice)
    assert secure_voice.get_attribute("src").startswith("blob:")
    assert "voice-" not in p.request.get(URL+"/api/v1/chats/"+cid+"/messages").text()
    # Tampered network ciphertext must fail authenticated decryption.
    m=next(m for m in response.json() if m.get("secure"))
    cipher_url=URL+"/api/v1/chats/"+cid+"/encrypted/"+str(m["id"])
    assert marker not in p.request.get(cipher_url).text()
    def tamper_cipher(route):
        reply=route.fetch()
        envelope=reply.json()
        envelope["tag"]=("A" if envelope["tag"][0]!="A" else "B")+envelope["tag"][1:]
        route.fulfill(response=reply,json=envelope)
    p.route(cipher_url,tamper_cipher)
    p.reload()
    p.locator(secure_row).click()
    expect(p.locator(".secure-locked").filter(has_text="Encryption operation failed")).to_be_visible(timeout=20000)
    expect(p.locator(".secure-clear").filter(has_text=marker)).to_have_count(0)
    p.unroute(cipher_url,tamper_cipher)
    p.reload()
    p.locator(secure_row).click()
    expect(p.locator(".secure-clear").filter(has_text=marker)).to_be_visible(timeout=20000)
    # Secure forwarding is a fresh signed/encrypted message; no plaintext target is offered.
    p.locator(".message").filter(has_text=marker).get_by_role("button",name="Forward securely").click()
    fd=p.get_by_role("dialog",name="Forward message")
    expect(fd.locator(".person")).to_have_count(2,timeout=10000)
    fd.locator(".person").filter(has_text="Automatic device trust").click()
    fd.get_by_role("button",name="Forward message",exact=True).click()
    q.get_by_role("button",name="Back",exact=True).click()
    q.locator(auto_row).filter(has_text="Test Owner").click()
    expect(q.locator(".message").filter(has_text=marker).filter(has_text="Forwarded")).to_have_count(1,timeout=20000)
    assert marker not in posts[-1], "Forward leaked encrypted plaintext"
    assert marker not in p.request.get(URL+"/api/v1/chats/"+cid+"/messages").text()
    # Refresh the actual Go-served build; durable history must survive.
    p.reload()
    p.locator(auto_row).filter(has_text="Test Member").click()
    expect(p.get_by_text("Hello back!",exact=True).last).to_be_visible()
    for page in [p,q]:
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth"), "horizontal overflow"
        assert page.evaluate("document.documentElement.scrollHeight <= innerHeight+2"), "document vertical overflow"
        assert page.evaluate("Boolean(navigator.serviceWorker) && window.isSecureContext"), "PWA origin"
    q.get_by_role("button",name="Back",exact=True).click()
    q.get_by_role("button",name="Settings",exact=True).click()
    q.get_by_role("textbox",name="Display name").fill("Test Member")
    q.get_by_role("textbox",name="About me").fill("A private test profile")
    q.get_by_role("button",name="Save",exact=True).click()
    expect(q.get_by_role("button",name="Save",exact=True)).to_be_disabled()
    p.get_by_role("button",name="More chat options",exact=True).click()
    p.get_by_role("button",name="Chat members",exact=True).click()
    expect(p.get_by_role("dialog").get_by_text("A private test profile",exact=True)).to_be_visible()
    p.get_by_role("button",name="Cancel",exact=True).click()
    member.grant_permissions(["notifications"],origin=URL)
    q.get_by_role("tab",name="Preferences",exact=True).click()
    q.get_by_role("button",name="Enable",exact=True).click()
    expect(q.get_by_role("button",name="Disable",exact=True)).to_be_visible()
    q.get_by_role("button",name="Disable",exact=True).click()
    expect(q.get_by_role("button",name="Enable",exact=True)).to_be_visible()
    q.get_by_role("dialog").get_by_role("combobox",name="Language").select_option("fa")
    q.get_by_role("dialog").get_by_role("combobox",name="ظاهر").select_option("dark")
    assert q.locator("html").get_attribute("dir")=="rtl"
    q.get_by_role("button",name="انصراف").click()
    assert q.evaluate("document.documentElement.scrollWidth <= innerWidth")
    # Group membership UI with a third independent account.
    p.get_by_role("button",name="Settings",exact=True).first.click()
    p.get_by_role("tab",name="Server & invites",exact=True).click()
    p.get_by_role("button",name="Create invitation").click()
    expect(p.get_by_role("textbox",name="Invitation token")).to_have_value(__import__("re").compile(r"^.{40,}$"))
    token = p.get_by_role("textbox",name="Invitation token").input_value()
    p.get_by_role("button",name="Cancel",exact=True).click()
    third=browser.new_context(viewport={"width": 390, "height": 844})
    z=third.new_page()
    z.goto(URL)
    z.get_by_role("button",name="Have an invitation?").click()
    z.get_by_label("Display name").fill("Test Third")
    z.get_by_label("Username").fill("testthird")
    z.get_by_label("Password",exact=True).fill("a third example password")
    z.get_by_label("Invitation token").fill(token)
    z.get_by_role("button",name="Create account").click()
    expect(z.get_by_role("heading",name="Messages")).to_be_visible()
    p.get_by_role("button",name="New chat",exact=True).last.click()
    p.get_by_role("button",name="Group",exact=True).click()
    p.get_by_label("Group name").fill("Example Team")
    p.get_by_role("dialog").get_by_role("button",name="Test Member").click()
    p.get_by_role("button",name="Create conversation (1)").click()
    expect(p.get_by_role("textbox",name="Write a message…")).to_be_visible()
    p.get_by_role("button",name="More chat options",exact=True).click()
    p.get_by_role("button",name="Chat members",exact=True).click()
    p.get_by_label("Username to add").fill("testthird")
    p.get_by_role("button",name="Add member",exact=True).click()
    expect(p.get_by_role("dialog").get_by_text("Test Third",exact=True)).to_be_visible()
    expect(z.get_by_role("button",name=__import__("re").compile("Example Team"))).to_be_visible(timeout=20000)
    z.get_by_role("button",name=__import__("re").compile("Example Team")).click()
    expect(z.get_by_role("textbox",name="Write a message…")).to_be_visible()
    p.once("dialog",lambda d:d.accept())
    p.get_by_role("button",name="Remove member Test Third").click()
    expect(z.get_by_role("button",name=__import__("re").compile("Example Team"))).to_have_count(0,timeout=20000)
    expect(z.get_by_role("textbox",name="Write a message…")).not_to_be_visible()
    p.get_by_role("button",name="Cancel",exact=True).click()
    p.locator(auto_row).filter(has_text="Test Member").click()
    expect(p.get_by_text("Hello back!",exact=True).last).to_be_visible()
    # Owner console: permissions, user suspension, invites, policies, verified backups/audit.
    assert z.request.get(URL+"/api/v1/admin/overview").status==403
    p.get_by_role("button",name="Server administration",exact=True).click()
    admin=p.get_by_role("dialog",name="Server administration")
    expect(admin.get_by_text("Server version",exact=True)).to_be_visible(timeout=15000)
    expect(admin.get_by_text(json.loads((Path(__file__).resolve().parents[1]/"web"/"package.json").read_text())["version"],exact=True)).to_be_visible()
    p.set_viewport_size({"width":390,"height":844})
    assert p.evaluate("document.querySelector('.admin-shell').scrollWidth <= innerWidth+1"), "admin mobile overflow"
    p.screenshot(path="/tmp/gochat-admin-mobile.png")
    p.set_viewport_size({"width":1440,"height":900})
    admin.get_by_role("button",name="Accounts",exact=True).click()
    admin.get_by_role("textbox",name="Search accounts").fill("testthird")
    row=admin.locator(".admin-row").filter(has_text="Test Third")
    expect(row).to_be_visible()
    p.once("dialog",lambda d:d.accept())
    row.get_by_role("button",name="Disable account").click()
    expect(row.get_by_text("Disabled",exact=True)).to_be_visible()
    assert z.request.get(URL+"/api/v1/me").status==401
    p.once("dialog",lambda d:d.accept())
    row.get_by_role("button",name="Enable account").click()
    expect(row.get_by_text("Active",exact=True)).to_be_visible()
    admin.get_by_role("button",name="Invitations",exact=True).click()
    admin.get_by_role("button",name="Create invitation").click()
    expect(admin.get_by_role("textbox",name="Invitations")).to_have_value(re.compile(r"^.{40,}$"))
    ir=admin.locator(".admin-row").filter(has_text=re.compile(r"Active"))
    expect(ir).to_have_count(1)
    p.once("dialog",lambda d:d.accept())
    ir.get_by_role("button",name="Revoke invitation").click()
    expect(ir).to_have_count(0)
    admin.get_by_role("button",name="Storage & retention",exact=True).click()
    admin.get_by_label("Per-account file quota (MiB)").fill("24")
    admin.get_by_label("Server file quota (MiB)").fill("48")
    admin.get_by_role("button",name="Save policy").click()
    expect(admin.get_by_text("Saved",exact=True)).to_be_visible()
    admin.get_by_role("button",name="Backups",exact=True).click()
    admin.get_by_role("button",name="Create verified backup").click()
    backup_row=admin.locator(".admin-row").filter(has_text=re.compile(r"gochat-.*\.sqlite"))
    expect(backup_row).to_be_visible(timeout=20000)
    expect(backup_row.get_by_role("button",name="Delete backup")).to_be_enabled()
    p.once("dialog",lambda d:d.accept())
    backup_row.get_by_role("button",name="Delete backup").click()
    expect(backup_row).to_have_count(0)
    admin.get_by_role("button",name="Activity",exact=True).click()
    expect(admin.get_by_text("Backup created",exact=True)).to_be_visible()
    expect(admin.get_by_text("Backup deleted",exact=True)).to_be_visible()
    p.screenshot(path="/tmp/gochat-admin-desktop.png")
    admin.get_by_role("button",name="Close",exact=True).click()
    third.close()
    p.screenshot(path="/tmp/gochat-desktop.png")
    q.screenshot(path="/tmp/gochat-mobile.png")
    p.evaluate("navigator.serviceWorker.ready")
    cached = p.evaluate("async () => { const keys = await caches.keys(); return (await Promise.all(keys.map(async k => (await (await caches.open(k)).keys()).map(r => new URL(r.url).pathname)))).flat(); }")
    assert "/" in cached and len(cached) > 5 and not any(x.startswith("/api/") for x in cached), cached
    owner.set_offline(True)
    p.reload(wait_until="domcontentloaded")
    expect(p.get_by_role("button", name="Try again")).to_be_visible(timeout=15000)
    assert not p.get_by_text("Hello back!", exact=True).count(), "private data cached in offline shell"
    owner.set_offline(False)
    # Sign out cleans all pending/draft state for this authenticated user.
    q.get_by_role("button",name="تنظیمات",exact=True).click()
    uid=q.request.get(URL+"/api/v1/me").json()["id"]
    q.get_by_role("tab",name="حریم خصوصی",exact=True).click()
    q.get_by_role("button",name="خروج",exact=True).click()
    expect(q.get_by_role("heading",name="خوش برگشتی")).to_be_visible()
    assert q.evaluate("""uid => new Promise(resolve=>{const r=indexedDB.open('gochat-private-v1',1);r.onsuccess=()=>{const d=r.result;const x=d.transaction('account').objectStore('account').get(uid);x.onsuccess=()=>{resolve(x.result===undefined);d.close()};};})""",uid), "local state remained after signout"
    assert not errors, errors
    print("PASS: owner setup, invitation, three browser sessions, text, file/image, voice recording, offline encrypted retry and draft privacy, profile, encrypted replies, refusal of plaintext edits and reactions, deletion, read state, search, group members, history reload, Persian/RTL, theme, owner admin, account restrictions, quotas, snapshot creation/deletion, audit, real E2EE device verification, text, file and tamper rejection, and desktop/mobile overflow")
    browser.close()
