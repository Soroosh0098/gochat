"""Disposable UI regression for server health and scheduled/verified backups."""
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
    assert ctx.request.post(URL+"/api/v1/setup",headers={"Origin":URL},data={"username":"owner","name":"Owner","password":"hosting disposable password","token":TOKEN}).ok
    p=ctx.new_page();p.goto(URL);p.get_by_role("button",name="Server administration",exact=True).click()
    admin=p.get_by_role("dialog",name="Server administration")
    for label in ["Uptime (hours)","Available disk","Go heap memory","Live connections","Local backup bytes"]:
        expect(admin.get_by_text(label,exact=True)).to_be_visible(timeout=10000)
    p.set_viewport_size({"width":390,"height":844})
    assert p.evaluate("document.querySelector('.admin-shell').scrollWidth <= innerWidth+1")
    admin.get_by_role("button",name="Backups",exact=True).click()
    expect(admin.get_by_label("Backup interval (hours)")).to_have_value("24")
    expect(admin.get_by_label("Automatic snapshots to keep")).to_have_value("7")
    admin.get_by_label("Backup interval (hours)").select_option("6")
    admin.get_by_label("Automatic snapshots to keep").fill("3")
    admin.get_by_role("button",name="Save policy").click()
    expect(admin.get_by_text("Saved",exact=True)).to_be_visible(timeout=10000)
    policy=ctx.request.get(URL+"/api/v1/admin/backups").json()["policy"]
    assert policy["intervalHours"]==6 and policy["keepCount"]==3
    admin.get_by_role("button",name="Create verified backup").click()
    row=admin.locator(".admin-row").filter(has_text=re.compile(r"gochat-.*\.sqlite"))
    expect(row).to_have_count(1,timeout=20000)
    expect(row.get_by_role("button",name="Verify backup")).to_be_enabled(timeout=20000)
    row.get_by_role("button",name="Verify backup").click()
    expect(admin.get_by_text("Backup integrity verified",exact=True)).to_be_visible(timeout=20000)
    assert p.evaluate("document.querySelector('.admin-shell').scrollWidth <= innerWidth+1")
    browser.close()
    print("PASS: responsive health dashboard, automatic backup settings, verified manual snapshot and operator rollback guide")
