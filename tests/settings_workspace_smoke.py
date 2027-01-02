"""Real browser settings and contact QR workflow on disposable GoChat only."""
import os
import tempfile
import subprocess
from pathlib import Path
from playwright.sync_api import sync_playwright,expect
URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8788")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
assert URL.startswith(("http://localhost:","http://127.0.0.1:"))
SHOTS=os.environ.get("GOCHAT_SETTINGS_SCREENSHOTS")
def shot(page,name):
    if SHOTS:
        Path(SHOTS).mkdir(parents=True,exist_ok=True)
        page.screenshot(path=str(Path(SHOTS)/f"{name}.png"))
with sync_playwright() as pw:
    args={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"):args["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**args)
    ctx=browser.new_context(viewport={"width":1440,"height":900})
    mobile=browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True)
    def post(c,path,body):
        r=c.request.post(URL+"/api/v1/"+path,data=body,headers={"Origin":URL});assert r.ok,(path,r.text());return r.json()
    owner=post(ctx,"setup",{"username":"avamorgan","name":"Ava Morgan","password":"a disposable test password","token":TOKEN})
    invite=post(ctx,"invites",{})["token"]
    member=post(mobile,"register",{"username":"armandemo","name":"Arman","password":"another disposable test password","token":invite})
    p=ctx.new_page();q=mobile.new_page()
    errors=[]
    for page in [p,q]:page.on("pageerror",lambda e:errors.append(str(e)))
    p.goto(URL);q.goto(URL)
    p.get_by_role("button",name="Settings",exact=True).first.click()
    dialog=p.get_by_role("dialog",name="Settings")
    expect(dialog.get_by_role("tab",name="Profile",exact=True)).to_have_attribute("aria-selected","true")
    expect(dialog.get_by_role("textbox",name="Your unique user ID")).to_have_value(owner["id"])
    expect(dialog.get_by_role("button",name="Create invitation")).to_have_count(0)
    shot(p,"settings-profile-desktop")
    # Keep unsaved profile form fields if the user visits another section.
    p.get_by_label("About me").fill("A disposable draft biography")
    p.get_by_role("tab",name="Profile",exact=True).focus()
    p.keyboard.press("ArrowDown")
    expect(p.get_by_role("tab",name="Preferences",exact=True)).to_be_focused()
    expect(dialog.get_by_label("Appearance")).to_be_visible()
    shot(p,"settings-preferences-desktop")
    p.keyboard.press("ArrowDown")
    expect(p.get_by_role("tab",name="Privacy & security",exact=True)).to_be_focused()
    expect(p.get_by_text("Active sessions (1)")).to_be_visible(timeout=10000)
    shot(p,"settings-security-desktop")
    p.keyboard.press("End")
    expect(p.get_by_role("tab",name="Server & invites",exact=True)).to_be_focused()
    expect(p.get_by_role("button",name="Create invitation")).to_be_visible()
    shot(p,"settings-hosting-desktop")
    p.keyboard.press("Home")
    expect(p.get_by_label("About me")).to_have_value("A disposable draft biography")
    p.get_by_role("button",name="Show contact QR").click()
    expect(p.locator(".contact-qr-paper svg")).to_be_visible()
    shot(p,"settings-contact-qr")
    # The generated code is actually read by the second authenticated user.
    # No directory browse or automatic conversation creation is permitted.
    with tempfile.TemporaryDirectory() as tmp:
        qr=Path(tmp)/"contact.png"
        p.locator(".contact-qr-paper").screenshot(path=str(qr))
        q.get_by_role("button",name="Settings",exact=True).last.click()
        expect(q.get_by_role("tab",name="Server & invites",exact=True)).to_have_count(0)
        q.get_by_role("tab",name="Preferences",exact=True).click()
        q.get_by_role("dialog").get_by_label("Appearance").select_option("dark")
        shot(q,"settings-preferences-mobile-dark")
        q.get_by_role("dialog").get_by_label("Language").select_option("fa")
        expect(q.locator("html")).to_have_attribute("dir","rtl")
        shot(q,"settings-preferences-mobile-persian")
        q.get_by_role("tab",name="تنظیمات",exact=True).focus()
        q.keyboard.press("ArrowLeft")
        expect(q.get_by_role("tab",name="حریم خصوصی",exact=True)).to_be_focused()
        q.keyboard.press("ArrowRight")
        expect(q.get_by_role("tab",name="تنظیمات",exact=True)).to_be_focused()
        for width,height in [(320,640),(390,844),(844,390)]:
            q.set_viewport_size({"width":width,"height":height})
            box=q.locator(".settings-dialog").bounding_box()
            assert box and box["x"]>=-1 and box["x"]+box["width"]<=width+2 and box["y"]+box["height"]<=height+2,box
            assert q.evaluate("document.querySelector('.settings-content').scrollWidth<=document.querySelector('.settings-content').clientWidth+2")
        q.set_viewport_size({"width":390,"height":844})
        q.get_by_role("dialog").get_by_label("زبان").select_option("en")
        q.get_by_role("button",name="Cancel",exact=True).click()
        expect(q.get_by_role("button",name="Settings",exact=True).last).to_be_focused()
        q.get_by_role("button",name="New chat",exact=True).last.click()
        expect(q.locator(".person")).to_have_count(0)
        # Generate a separate valid QR for a different origin; the real
        # browser must reject it without disclosing or searching the ID.
        wrong=Path(tmp)/"wrong-server.png"
        svg=subprocess.check_output(["node","-e", "const R=require('react'), D=require('react-dom/server'), Q=require('qrcode.react'); console.log(D.renderToStaticMarkup(R.createElement(Q.QRCodeSVG,{value:JSON.stringify(['gochat-contact-v1','https://other.invalid',process.argv[1]]),size:240,marginSize:4})))",owner["id"]],cwd=Path(__file__).resolve().parents[1]/"web",text=True)
        otherpage=ctx.new_page();otherpage.set_content(svg);otherpage.locator("svg").screenshot(path=str(wrong));otherpage.close()
        q.get_by_label("Read contact QR from photo").set_input_files(str(wrong))
        expect(q.get_by_text("This is not another person's contact QR for this server.")).to_be_visible(timeout=10000)
        expect(q.get_by_role("textbox",name="Enter the complete user ID")).to_have_value("")
        expect(q.locator(".person")).to_have_count(0)
        q.get_by_label("Read contact QR from photo").set_input_files(str(qr))
        expect(q.get_by_role("textbox",name="Enter the complete user ID")).to_have_value(owner["id"],timeout=15000)
        expect(q.get_by_role("dialog").get_by_role("button",name="Ava Morgan")).to_be_visible(timeout=15000)
        assert mobile.request.get(URL+"/api/v1/chats").json()==[], "QR import must not create a conversation"
        expect(q.get_by_role("button",name="Create conversation (0)")).to_be_disabled()
        shot(q,"contact-qr-read-mobile")
        q.get_by_role("dialog").get_by_role("button",name="Ava Morgan").click()
        expect(q.get_by_role("button",name="Create conversation (1)")).to_be_enabled()
    assert not errors,errors
    browser.close()
    print("PASS: localized settings, keyboard navigation, profile draft, real local contact QR, owner-only controls, and responsive layouts")
