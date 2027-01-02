"""Messaging-first layout, bounded live history, and overflow controls.
Run only against a fresh disposable GoChat process.
"""
import os
from secure_test_helpers import open_enrolled_page,seed_legacy_history,send_text
from playwright.sync_api import sync_playwright, expect
URL = os.environ.get("GOCHAT_TEST_URL", "http://localhost:8788")
TOKEN = os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith(("http://localhost:", "http://127.0.0.1:")):
    raise SystemExit("Local test instances only")

with sync_playwright() as pw:
    launch={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"):
        launch["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**launch)
    pctx=browser.new_context(viewport={"width":1280,"height":800})
    qctx=browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True)
    def post(ctx,path,body):
        r=ctx.request.post(URL+"/api/v1/"+path,data=body,headers={"Origin":URL})
        assert r.ok,(path,r.status,r.text())
        return r.json()
    post(pctx,"setup",{"username":"workspaceowner","name":"Workspace Owner","password":"disposable password here","token":TOKEN})
    token=post(pctx,"invites",{})["token"]
    member=post(qctx,"register",{"username":"workspacemember","name":"Workspace Member","password":"disposable other password here","token":token})
    # Seed bounded historical cleartext only; real live events use browser ciphertext.
    chat=post(pctx,"chats",{"kind":"direct","members":[member["id"]],"encrypted":True,"firstContact":True})["id"]
    seed_legacy_history(URL,pctx,chat,[(f"workspace-msg-{i:03d}",f"Workspace message {i:03d}") for i in range(102)])
    p=open_enrolled_page(pctx,URL,"workspaceowner","disposable password here")
    q=open_enrolled_page(qctx,URL,"workspacemember","disposable other password here")
    p.locator(".chat-row").filter(has_text="Workspace Member").click()
    q.locator(".chat-row").filter(has_text="Workspace Owner").click()
    expect(p.locator("[data-message-id]")).to_have_count(100,timeout=20000)
    expect(q.locator("[data-message-id]")).to_have_count(100,timeout=20000)
    expect(p.locator(".day-divider time").first).to_be_visible()
    # Disclosures hide utilities by default and do not consume timeline height.
    expect(p.get_by_role("button",name="Delete conversation",exact=True)).to_have_count(0)
    menu=p.get_by_role("button",name="More chat options",exact=True)
    menu.click()
    expect(menu).to_have_attribute("aria-expanded","true")
    expect(p.get_by_role("button",name="Delete conversation",exact=True)).to_be_visible()
    expect(p.get_by_role("button",name="Chat organization",exact=True)).to_be_visible()
    p.keyboard.press("Escape")
    expect(menu).to_have_attribute("aria-expanded","false")
    expect(menu).to_be_focused()
    expect(p.get_by_role("button",name="Create poll",exact=True)).to_have_count(0)
    p.get_by_role("button",name="More message options",exact=True).click()
    expect(p.get_by_role("button",name="Create poll",exact=True)).to_be_visible()
    expect(p.get_by_role("button",name="Schedule message",exact=True)).to_be_visible()
    p.locator(".composer textarea").click()
    expect(p.get_by_role("button",name="More message options",exact=True)).to_have_attribute("aria-expanded","false")
    # Keep reader position across an actual incoming message, even when the
    # oldest row rotates out of the 100-message window.
    p.evaluate("""() => {
        const box=document.querySelector('.message-scroll');
        const target=document.querySelectorAll('[data-message-id]')[38];
        box.scrollTop+=target.getBoundingClientRect().top-box.getBoundingClientRect().top-50;
    }""")
    jump=p.get_by_role("button",name="Jump to latest messages",exact=True)
    expect(jump).to_be_visible(timeout=5000)
    anchor=p.evaluate("""() => {
        const box=document.querySelector('.message-scroll'), top=box.getBoundingClientRect().top;
        const el=[...box.querySelectorAll('[data-message-id]')].find(x=>x.getBoundingClientRect().bottom>=top+4);
        return {id:el.dataset.messageId,offset:el.getBoundingClientRect().top-top};
    }""")
    send_text(q,"Live incoming workspace marker")
    received=qctx.request.get(URL+f"/api/v1/chats/{chat}/messages").json()[-1]
    assert received["secure"] and "Live incoming workspace marker" not in str(received)
    expect(p.locator(f'[data-message-id="{received["id"]}"]')).to_have_count(1,timeout=20000)
    expect(p.locator("[data-message-id]")).to_have_count(100)
    actual=p.evaluate("""id => {
        const box=document.querySelector('.message-scroll');
        const el=document.querySelector('[data-message-id="'+id+'"]');
        return el.getBoundingClientRect().top-box.getBoundingClientRect().top;
    }""",anchor["id"])
    assert abs(actual-anchor["offset"])<18,(anchor,actual)
    expect(jump).to_be_visible()
    jump.click()
    p.wait_for_function("""() => {
      const box=document.querySelector('.message-scroll');
      return box.scrollHeight-box.scrollTop-box.clientHeight<10;
    }""")
    expect(jump).to_have_count(0)
    expect(p.locator(".secure-clear").filter(has_text="Live incoming workspace marker")).to_be_visible(timeout=20000)
    send_text(q,"Following bottom marker")
    expect(p.locator(".message").filter(has_text="Following bottom marker")).to_have_count(1,timeout=20000)
    p.wait_for_function("""() => {
      const box=document.querySelector('.message-scroll');
      return box.scrollHeight-box.scrollTop-box.clientHeight<10;
    }""")
    # Small-screen handset and landscape keyboard-sized layout; same utility
    # actions must remain visible and no content may overflow the viewport.
    for width,height in [(320,640),(390,844),(740,400)]:
        q.set_viewport_size({"width":width,"height":height})
        expect(q.locator(".chat-title")).to_be_visible()
        try:
            q.wait_for_function("""() => {
              const box=document.querySelector('.composer').getBoundingClientRect();
              return document.documentElement.scrollWidth <= innerWidth+1 && box.bottom <= innerHeight+2;
            }""",timeout=3000)
        except Exception:
            print("Viewport diagnostics",q.evaluate("""() => ({inner:[innerWidth,innerHeight],client:[document.documentElement.clientWidth,document.documentElement.clientHeight],scroll:[document.documentElement.scrollWidth,document.documentElement.scrollHeight],composer:document.querySelector('.composer').getBoundingClientRect().toJSON(),workspace:document.querySelector('.workspace').getBoundingClientRect().toJSON(),visual:[visualViewport.width,visualViewport.height,visualViewport.offsetTop]})"""))
            raise
        assert q.locator(".chat-title").bounding_box()["width"]>35
        q.get_by_role("button",name="More chat options",exact=True).click()
        expect(q.get_by_role("button",name="Chat safety",exact=True)).to_be_visible()
        assert q.evaluate("""() => {
          const box=document.querySelector('.chat-options').getBoundingClientRect();
          return box.left>=-1&&box.right<=innerWidth+1;
        }"""),(width,height)
        q.keyboard.press("Escape")
        q.get_by_role("button",name="More message options",exact=True).click()
        expect(q.get_by_role("button",name="Schedule message",exact=True)).to_be_visible()
        q.keyboard.press("Escape")
    # A newer server version is a single compact status/action in the chat,
    # not a full release panel. The detailed version info remains in Settings.
    q.set_viewport_size({"width":390,"height":844})
    q.route("**/healthz",lambda route:route.fulfill(json={"status":"ok","version":"99.0.0"}))
    q.evaluate("window.dispatchEvent(new Event('focus'))")
    update=q.locator(".app-version-mobile-only .app-update-action")
    expect(update).to_be_visible(timeout=12000)
    expect(q.locator(".app-version-mobile-only .app-version-details")).not_to_be_visible()
    assert q.locator(".app-version-mobile-only").bounding_box()["height"]<90
    assert q.evaluate("document.querySelector('.composer').getBoundingClientRect().bottom<=innerHeight+2")
    q.unroute("**/healthz")
    q.evaluate("window.dispatchEvent(new Event('focus'))")
    expect(update).to_have_count(0,timeout=12000)
    # Persian RTL and dark theme using actual user preferences across a reload.
    q.set_viewport_size({"width":390,"height":844})
    q.get_by_role("button",name="Back",exact=True).click()
    q.get_by_role("button",name="Settings",exact=True).click()
    q.get_by_role("tab",name="Preferences",exact=True).click()
    q.get_by_role("dialog").get_by_label("Appearance").select_option("dark")
    q.get_by_role("dialog").get_by_label("Language").select_option("fa")
    expect(q.locator("html")).to_have_attribute("dir","rtl")
    expect(q.locator("html")).to_have_attribute("data-theme","dark")
    q.get_by_role("button",name="انصراف",exact=True).click()
    q.locator(".chat-row").filter(has_text="Workspace Owner").click()
    q.get_by_role("button",name="گزینه‌های بیشتر گفتگو",exact=True).click()
    expect(q.get_by_role("button",name="حذف گفتگو",exact=True)).to_be_visible()
    assert q.evaluate("""() => {
      const m=document.querySelector('.chat-options').getBoundingClientRect();
      return m.left>=-1 && m.right<=innerWidth+1 && document.documentElement.scrollWidth<=innerWidth+1;
    }""")
    browser.close()
    print("PASS: messaging-first menus, keyboard dismissal, 100-item real-time anchor, bottom following, day label, portrait/landscape, RTL and dark theme")
