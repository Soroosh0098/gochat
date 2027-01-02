"""Real authenticated app, hidden encrypted draft and explicit update consent.
By default the candidate's server version response is simulated; optional
GOCHAT_TEST_NEXT_BINARY switches to a second actual binary with the same
disposable local DB. Never connect to a live service.
"""
import os, pathlib, socket, subprocess, tempfile, time, urllib.request
from playwright.sync_api import sync_playwright, expect
from secure_test_helpers import open_enrolled_page, send_text

binary=os.environ.get("GOCHAT_TEST_BINARY","/tmp/gochat")
next_binary=os.environ.get("GOCHAT_TEST_NEXT_BINARY")
with socket.socket() as sock:
    sock.bind(("127.0.0.1",0)); port=sock.getsockname()[1]
URL=f"http://localhost:{port}"
with tempfile.TemporaryDirectory(prefix="gochat-pwa-update-") as data:
    env={**os.environ,"GOCHAT_ORIGIN":URL,"GOCHAT_ADDR":f"127.0.0.1:{port}","GOCHAT_DATA_DIR":data,"GOCHAT_SETUP_TOKEN":os.urandom(32).hex(),"GOCHAT_INSECURE_DEV":"true"}
    def start(executable):
        proc=subprocess.Popen([executable],env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        for _ in range(100):
            try:
                with urllib.request.urlopen(URL+"/healthz",timeout=1) as r:
                    if r.status==200: return proc
            except OSError: pass
            time.sleep(.1)
        proc.terminate();proc.wait(timeout=5);raise AssertionError("server failed to start")
    proc=start(binary)
    try:
        with sync_playwright() as pw:
            opts={"args":["--no-sandbox"]}
            if os.environ.get("CHROMIUM_PATH"):opts["executable_path"]=os.environ["CHROMIUM_PATH"]
            browser=pw.chromium.launch(**opts)
            a,b=[browser.new_context(viewport={"width":1280,"height":850}) for _ in range(2)]
            def post(c,path,body):
                r=c.request.post(URL+"/api/v1/"+path,headers={"Origin":URL},data=body);assert r.ok,(path,r.text());return r.json()
            def get(c,path):
                r=c.request.get(URL+"/api/v1/"+path);assert r.ok,(path,r.text());return r.json()
            owner=post(a,"setup",{"username":"updateowner","name":"Update Owner","password":"disposable password owner","token":env["GOCHAT_SETUP_TOKEN"]})
            member=post(b,"register",{"username":"updatepeer","name":"Update Peer","password":"disposable password peer","token":post(a,"invites",{})["token"]})
            direct=post(a,"chats",{"kind":"direct","members":[member["id"]],"encrypted":True,"firstContact":True})["id"]
            post(a,"chats",{"kind":"group","title":"Second Room","members":[member["id"]],"encrypted":True,"firstContact":True})
            p=open_enrolled_page(a,URL,"updateowner","disposable password owner")
            q=open_enrolled_page(b,URL,"updatepeer","disposable password peer")
            p.evaluate("navigator.serviceWorker.ready")
            p.wait_for_function("Boolean(navigator.serviceWorker.controller)")
            original_version=p.request.get(URL+"/healthz").json()["version"]
            device=get(a,"crypto/devices")[0]["id"]
            p.locator(".chat-row").filter(has_text="Update Peer").click()
            q.locator(".chat-row").filter(has_text="Update Owner").click()
            expect(p.get_by_text("Encrypted · identity not independently verified",exact=True)).to_be_visible(timeout=15000)
            marker="Existing encrypted history must survive update"
            send_text(p,marker)
            expect(q.locator(".secure-clear").filter(has_text=marker)).to_be_visible(timeout=20000)
            draft="Unsent hidden encrypted draft"
            p.get_by_role("textbox",name="Write a message…").fill(draft)
            p.locator(".chat-row").filter(has_text="Second Room").click()
            if next_binary:
                proc.terminate();proc.wait(timeout=10);proc=start(next_binary)
                next_version=p.request.get(URL+"/healthz").json()["version"]
                assert next_version!=original_version
            else:
                parts=original_version.split(".");parts[-1]=str(int(parts[-1])+1);next_version=".".join(parts)
                p.route("**/healthz",lambda route:route.fulfill(json={"status":"ok","version":next_version}))
            def open_updates():
                p.get_by_role("button",name="Settings",exact=True).first.click()
                p.get_by_role("tab",name="App & updates",exact=True).click()
                panel=p.get_by_role("dialog",name="Settings")
                panel.get_by_role("button",name="Check for updates",exact=True).click()
                update=panel.get_by_role("button",name="Update app",exact=True)
                expect(update).to_be_enabled(timeout=20000)
                expect(panel.get_by_text("Unsent encrypted drafts or selected files",exact=False)).to_be_visible()
                return update
            update=open_updates()
            seen=[]
            def cancel(d):
                seen.append(d.message);d.dismiss()
            p.once("dialog",cancel)
            update.click()
            for _ in range(40):
                if seen:break
                p.wait_for_timeout(100)
            assert seen and "1 unsent encrypted draft" in seen[0],seen
            expect(update).to_be_enabled()
            p.get_by_role("dialog",name="Settings").get_by_role("button",name="Cancel",exact=True).click()
            p.locator(".chat-row").filter(has_text="Update Peer").click()
            expect(p.get_by_role("textbox",name="Write a message…")).to_have_value(draft)
            p.locator(".chat-row").filter(has_text="Second Room").click()
            update=open_updates()
            accepted=[]
            def confirm(d):
                accepted.append(d.message);d.accept()
            p.once("dialog",confirm)
            with p.expect_navigation(wait_until="domcontentloaded",timeout=30000):
                update.click()
            assert accepted and "1 unsent encrypted draft" in accepted[0]
            expect(p.get_by_role("heading",name="Messages")).to_be_visible(timeout=20000)
            p.locator(".chat-row").filter(has_text="Update Peer").click()
            expect(p.get_by_role("textbox",name="Write a message…")).to_have_value("")
            assert get(a,"crypto/devices")[0]["id"]==device
            assert get(a,"me")["id"]==owner["id"]
            expect(p.locator(".secure-clear").filter(has_text=marker)).to_be_visible(timeout=20000)
            assert len(get(a,f"chats/{direct}/messages"))==1
            if next_binary:
                p.get_by_role("button",name="Settings",exact=True).first.click()
                p.get_by_role("tab",name="App & updates",exact=True).click()
                panel=p.get_by_role("dialog",name="Settings")
                expect(panel.locator(".app-version-details")).to_contain_text(f"Installed version: v{next_version}")
                expect(panel.get_by_text("You're up to date",exact=True)).to_be_visible(timeout=20000)
            browser.close()
            print("PASS: authenticated hidden draft update button, declined confirmation preserves draft, accepted reload preserves device/session/encrypted history and does not send draft. "+("Two actual binaries." if next_binary else "Version mismatch simulated; real app and backend."))
    finally:
        if proc.poll() is None: proc.terminate(); proc.wait(timeout=10)
