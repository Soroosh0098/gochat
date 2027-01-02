"""Exercise the actual exported app and service-worker update lifecycle offline.
A disposable localhost server presents a second worker and changed server
version. No production service or real user account is used.
"""
import json
import os
import re
import threading
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from playwright.sync_api import sync_playwright, expect

ROOT = Path(__file__).resolve().parents[1] / "web" / "out"
VERSION = json.loads((ROOT.parent / "package.json").read_text())["version"]
NEXT = ".".join(VERSION.split(".")[:-1] + [str(int(VERSION.split(".")[-1]) + 1)])
template = (ROOT / "sw.js").read_text()
original_cache = re.search(r'const CACHE = "([^"]+)"', template).group(1)
updated_cache = original_cache + "-update-smoke"
state = {"new": False, "navigations": 0}

class LocalHandler(SimpleHTTPRequestHandler):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, directory=str(ROOT), **kwargs)

    def log_message(self, *args): pass

    def end_headers(self):
        self.send_header("Cache-Control", "no-store")
        super().end_headers()

    def payload(self, data, kind="application/json", status=200):
        self.send_response(status)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        path = self.path.split("?", 1)[0]
        if path == "/healthz":
            return self.payload(json.dumps({"status":"ok", "version":NEXT if state["new"] else VERSION}).encode())
        if path == "/sw.js":
            content = template.replace(original_cache, updated_cache) if state["new"] else template
            return self.payload(content.encode(), "application/javascript")
        if path == "/api/v1/status":
            return self.payload(b'{"needsSetup":false}')
        if path == "/api/v1/me":
            return self.payload(b'{"error":"unauthorized"}', status=401)
        if path == "/":
            state["navigations"] += 1
        return super().do_GET()

server = ThreadingHTTPServer(("127.0.0.1", 0), LocalHandler)
threading.Thread(target=server.serve_forever, daemon=True).start()
try:
    with sync_playwright() as pw:
        launch = {"args": ["--no-sandbox"]}
        if os.environ.get("CHROMIUM_PATH"): launch["executable_path"] = os.environ["CHROMIUM_PATH"]
        browser = pw.chromium.launch(**launch)
        page = browser.new_page()
        page.goto(f"http://localhost:{server.server_port}/")
        expect(page.get_by_text(f"GoChat v{VERSION}", exact=True)).to_be_visible(timeout=20000)
        page.evaluate("navigator.serviceWorker.ready")
        page.wait_for_function("Boolean(navigator.serviceWorker.controller)")
        assert original_cache in page.evaluate("caches.keys()")
        state["new"] = True
        page.evaluate("window.dispatchEvent(new Event('focus'))")
        update = page.get_by_role("button", name="Update app", exact=True)
        expect(update).to_be_visible(timeout=20000)
        expect(page.get_by_text(f"v{NEXT}", exact=True)).to_be_visible()
        before = state["navigations"]
        with page.expect_navigation(wait_until="domcontentloaded", timeout=25000):
            update.click()
        expect(page.get_by_text(f"GoChat v{VERSION}", exact=True)).to_be_visible(timeout=15000)
        assert state["navigations"] > before, "update must navigate to current network shell"
        page.wait_for_function("(key) => caches.keys().then(keys => keys.includes(key))", arg=updated_cache)
        # The static JS intentionally stays at VERSION: UI detects mismatch
        # rather than lying that it has become the new frontend version.
        expect(page.get_by_text("Update available", exact=True)).to_be_visible()
        browser.close()
        print("PASS: actual service worker updated on explicit action, network shell reloaded, frontend version comparison")
finally:
    server.shutdown()
    server.server_close()
