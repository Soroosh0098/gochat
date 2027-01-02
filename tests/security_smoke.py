"""Disposable security settings UI: individual sessions, expiry and device password confirmation."""
import os,re,time
from playwright.sync_api import sync_playwright,expect
URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8788")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
assert URL.startswith(("http://localhost:","http://127.0.0.1:"))
with sync_playwright() as pw:
    args={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"): args["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**args)
    ctx=browser.new_context()
    second=browser.new_context()
    headers={"Origin":URL}
    password="security fixture disposable password"
    assert ctx.request.post(URL+"/api/v1/setup",headers=headers,data={"username":"owner","name":"Owner","password":password,"token":TOKEN}).ok
    assert second.request.post(URL+"/api/v1/login",headers=headers,data={"username":"owner","password":password}).ok
    p=ctx.new_page();p.goto(URL);p.get_by_role("button",name="Settings",exact=True).first.click()
    dialog=p.get_by_role("dialog",name="Settings")
    dialog.get_by_role("tab",name="Privacy & security",exact=True).click()
    expect(dialog.get_by_text("Active sessions (2)")).to_be_visible(timeout=10000)
    p.once("dialog",lambda d:d.accept())
    dialog.get_by_role("button",name="Sign out this session").click()
    expect(dialog.get_by_text("Active sessions (1)")).to_be_visible(timeout=10000)
    assert second.request.get(URL+"/api/v1/me").status==401 and ctx.request.get(URL+"/api/v1/me").ok
    dialog.get_by_role("tab",name="Server & invites",exact=True).click()
    dialog.get_by_label("Expires after").select_option("1")
    dialog.get_by_role("button",name="Create invitation").click()
    expect(dialog.get_by_role("textbox",name="Invitation token")).to_have_value(re.compile(r"^.{40,}$"))
    invites=ctx.request.get(URL+"/api/v1/admin/invites").json()
    assert len(invites)==1 and 3500<invites[0]["expiresAt"]-time.time()<3700
    dialog.get_by_role("tab",name="Privacy & security",exact=True).click()
    dialog.get_by_role("button",name="Encrypted devices",exact=True).click()
    crypto=p.get_by_role("dialog",name="Encrypted devices")
    crypto.get_by_label("Device name").fill("Security test browser")
    crypto.get_by_label("Confirm account password").fill("wrong password")
    crypto.get_by_role("button",name="Create keys on this device").click()
    expect(crypto.get_by_text("The account password is incorrect.")).to_be_visible(timeout=10000)
    assert ctx.request.get(URL+"/api/v1/crypto/devices").json()==[]
    crypto.get_by_label("Confirm account password").fill(password)
    crypto.get_by_role("button",name="Register this device").click()
    expect(crypto.locator("[data-current-fingerprint]")).to_be_visible(timeout=10000)
    card=crypto.locator(".crypto-device").filter(has_text="Security test browser")
    card.get_by_role("button",name="Rename device").click()
    card.get_by_label("Device name").fill("Renamed browser")
    card.get_by_role("button",name="Rename device").last.click()
    expect(crypto.locator(".crypto-device").filter(has_text="Renamed browser")).to_be_visible()
    card=crypto.locator(".crypto-device").filter(has_text="Renamed browser")
    card.get_by_role("button",name="Revoke device").click()
    card.get_by_label("Confirm account password").fill(password)
    card.get_by_role("button",name="Revoke device").last.click()
    expect(crypto.get_by_text("Revoked / not a current recipient",exact=True)).to_be_visible(timeout=10000)
    assert not ctx.request.get(URL+"/api/v1/crypto/devices").json()[0]["active"]
    browser.close()
    print("PASS: scoped session revocation, chosen invite expiry, password-gated device enrollment, rename and revoke")
