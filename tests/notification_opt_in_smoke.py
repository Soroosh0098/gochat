"""Browser notification onboarding on a disposable GoChat instance.
The permission chooser is simulated; the real app's user-gesture and
account-specific persistence are tested without issuing OS notifications.
"""
import os
from playwright.sync_api import sync_playwright, expect
URL = os.environ.get("GOCHAT_TEST_URL", "http://localhost:8788")
TOKEN = os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith(("http://localhost:", "http://127.0.0.1:")):
    raise SystemExit("Local test instances only")

PERMISSION_HARNESS = """
(() => {
  let decision = "default";
  window.__notificationRequests = [];
  Object.defineProperty(Notification, "permission", {configurable: true, get: () => decision});
  Notification.requestPermission = async () => {
    window.__notificationRequests.push(navigator.userActivation.isActive);
    decision = window.__denyNotifications ? "denied" : "granted";
    return decision;
  };
})();
"""

with sync_playwright() as pw:
    args = {"args": ["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"):
        args["executable_path"] = os.environ["CHROMIUM_PATH"]
    browser = pw.chromium.launch(**args)
    ctx = browser.new_context(viewport={"width": 390, "height": 844}, is_mobile=True, has_touch=True)
    ctx.add_init_script(PERMISSION_HARNESS)
    p = ctx.new_page()
    p.goto(URL)
    expect(p.get_by_role("heading", name="Set up GoChat")).to_be_visible(timeout=15000)
    p.get_by_label("Display name").fill("Notify Owner")
    p.get_by_label("Username").fill("notifyowner")
    p.get_by_label("Password", exact=True).fill("a disposable test password")
    p.get_by_label("Setup token").fill(TOKEN)
    p.get_by_role("button", name="Create account").click()
    enable = p.get_by_role("button", name="Enable notifications", exact=True)
    expect(enable).to_be_visible(timeout=15000)
    assert p.evaluate("window.__notificationRequests") == [], "permission must not be requested before user gesture"
    account = p.request.get(URL + "/api/v1/me").json()["id"]
    enable.click()
    expect(enable).to_have_count(0)
    assert p.evaluate("window.__notificationRequests") == [True], "permission must be requested inside the opt-in gesture"
    assert p.evaluate("(id) => localStorage.getItem('gochat-notify:' + id)", account) == "1"
    assert p.evaluate("(id) => localStorage.getItem('gochat-notify-prompt:' + id)", account) == "1"

    # A separate browser/session has an independent app preference.
    other = browser.new_context()
    other.add_init_script(PERMISSION_HARNESS)
    q = other.new_page()
    q.goto(URL)
    expect(q.get_by_role("heading", name="Welcome back")).to_be_visible(timeout=15000)
    q.get_by_label("Username").fill("notifyowner")
    q.get_by_label("Password", exact=True).fill("a disposable test password")
    q.get_by_role("button", name="Sign in").click()
    expect(q.get_by_role("button", name="Enable notifications", exact=True)).to_be_visible(timeout=15000)
    q.get_by_role("button", name="Not now", exact=True).click()
    expect(q.get_by_role("button", name="Enable notifications", exact=True)).to_have_count(0)
    assert q.evaluate("window.__notificationRequests") == []
    assert q.evaluate("(id) => localStorage.getItem('gochat-notify:' + id)", account) is None
    q.reload()
    expect(q.get_by_role("heading", name="Messages")).to_be_visible(timeout=15000)
    expect(q.get_by_role("button", name="Enable notifications", exact=True)).to_have_count(0)
    assert q.evaluate("window.__notificationRequests") == []

    # Denied OS permission is not stored as enabled.
    denied = browser.new_context()
    denied.add_init_script(PERMISSION_HARNESS)
    r = denied.new_page()
    r.goto(URL)
    expect(r.get_by_role("heading", name="Welcome back")).to_be_visible(timeout=15000)
    r.get_by_label("Username").fill("notifyowner")
    r.get_by_label("Password", exact=True).fill("a disposable test password")
    r.get_by_role("button", name="Sign in").click()
    expect(r.get_by_role("button", name="Enable notifications", exact=True)).to_be_visible(timeout=15000)
    r.evaluate("window.__denyNotifications = true")
    r.get_by_role("button", name="Enable notifications", exact=True).click()
    expect(r.get_by_role("button", name="Enable notifications", exact=True)).to_have_count(0)
    assert r.evaluate("window.__notificationRequests") == [True]
    assert r.evaluate("(id) => localStorage.getItem('gochat-notify:' + id)", account) is None
    browser.close()
    print("PASS: localized opt-in shown after sign-in; user gesture, account-specific enable and dismissal, reload persistence, denied permission.")
