"""Disposable localhost fixtures for the encrypted-only UI suite.

Seed legacy rows only for old-history/pagination cases. New user messages
must go through the actual browser's crypto path. Never use a deployed DB.
"""
import os
import pathlib
import sqlite3
import time
import hashlib
from playwright.sync_api import expect

def open_enrolled_page(context, url, username, password):
    assert url.startswith(("http://localhost:", "http://127.0.0.1:"))
    r=context.request.post(url+"/api/v1/logout",data={},headers={"Origin":url})
    assert r.ok, r.text()
    p=context.new_page()
    p.goto(url)
    p.get_by_label("Username").fill(username)
    p.get_by_label("Password",exact=True).fill(password)
    p.get_by_role("button",name="Sign in",exact=True).click()
    expect(p.get_by_role("heading",name="Messages")).to_be_visible(timeout=20000)
    devices=context.request.get(url+"/api/v1/crypto/devices")
    assert devices.ok and any(d["active"] for d in devices.json())
    return p

def seed_legacy_history(url,context,chat,rows):
    assert url.startswith(("http://localhost:", "http://127.0.0.1:"))
    d=pathlib.Path(os.environ["GOCHAT_DATA_DIR"]).resolve()
    assert d.is_dir() and d.is_relative_to(pathlib.Path("/tmp")) and os.environ.get("GOCHAT_SETUP_TOKEN")==os.environ.get("GOCHAT_TEST_SETUP_TOKEN")
    owner=context.request.get(url+"/api/v1/me").json()["id"]
    with sqlite3.connect(d/"gochat.sqlite",timeout=5) as db:
        assert db.execute("SELECT COUNT(*) FROM users").fetchone()[0] <= 8
        assert db.execute("SELECT 1 FROM members WHERE conversation_id=? AND user_id=?",(chat,owner)).fetchone()
        assert db.execute("SELECT COUNT(*) FROM messages WHERE conversation_id=?",(chat,)).fetchone()[0]==0
        for i,(cid,body) in enumerate(rows):
            mid=db.execute("INSERT INTO messages(conversation_id,sender_id,client_id,body,created_at) VALUES(?,?,?,?,?)",(chat,owner,cid,body,int(time.time()*1000)+i)).lastrowid
            db.execute("INSERT INTO message_details(message_id,original_hash) VALUES(?,?)",(mid,hashlib.sha256(body.encode()).hexdigest()))
def send_text(page,text):
    page.get_by_role("textbox",name="Write a message…").fill(text)
    page.get_by_role("button",name="Send",exact=True).click()
    expect(page.locator(".message:not(.pending)").filter(has_text=text)).to_be_visible(timeout=20000)
