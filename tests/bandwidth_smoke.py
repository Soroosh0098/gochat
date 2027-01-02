"""Disposable local GoChat only: adaptive media, interrupted range download, delta sync."""
import struct
import zlib
import os
import random
from pathlib import Path
from secure_test_helpers import open_enrolled_page,send_text
from playwright.sync_api import sync_playwright,expect
URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8788")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
if not URL.startswith(("http://localhost:","http://127.0.0.1:")):
    raise SystemExit("Local test instances only")
with sync_playwright() as pw:
    launch={"args":["--no-sandbox"]}
    if os.environ.get("CHROMIUM_PATH"): launch["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**launch)
    p=browser.new_context(viewport={"width":1280,"height":800})
    q=browser.new_context(viewport={"width":390,"height":844},is_mobile=True,has_touch=True,accept_downloads=True)
    def post(ctx,path,body):
        r=ctx.request.post(URL+"/api/v1/"+path,data=body,headers={"Origin":URL})
        assert r.ok,(path,r.status,r.text())
        return r.json()
    owner=post(p,"setup",{"username":"bandwidthowner","name":"Bandwidth Owner","password":"disposable password here","token":TOKEN})
    token=post(p,"invites",{})["token"]
    member=post(q,"register",{"username":"bandwidthmember","name":"Bandwidth Member","password":"another disposable password","token":token})
    chat=post(p,"chats",{"kind":"direct","encrypted":True,"firstContact":True,"members":[member["id"]]})["id"]
    pixels=random.Random(42).randbytes(800*800*3)
    def chunk(name,data): return struct.pack(">I",len(data))+name+data+struct.pack(">I",zlib.crc32(name+data)&0xffffffff)
    photo=b"\x89PNG\r\n\x1a\n"+chunk(b"IHDR",struct.pack(">IIBBBBB",800,800,8,2,0,0,0))+chunk(b"IDAT",zlib.compress(b"".join(b"\0"+pixels[i:i+2400] for i in range(0,len(pixels),2400))))+chunk(b"IEND",b"")
    payload=random.Random(44).randbytes(250000)
    q.add_init_script("localStorage.setItem('gochat-bandwidth-v1','on')")
    one=open_enrolled_page(p,URL,"bandwidthowner","disposable password here")
    two=open_enrolled_page(q,URL,"bandwidthmember","another disposable password")
    one.locator(".chat-row").filter(has_text="Bandwidth Member").click()
    send_text(one,"Initial history")
    def upload_ui(name,content,mime):
        one.locator("input[type=file]").set_input_files({"name":name,"mimeType":mime,"buffer":content})
        if mime.startswith("image/"):
            one.get_by_role("combobox",name="Attachment quality").select_option("original")
        with one.expect_response(lambda r: r.request.method=="POST" and (r.url.endswith("/encrypted") or r.url.endswith("/finish") ) and r.ok,timeout=45000) as sent:
            one.get_by_role("button",name="Send",exact=True).click()
        meta=sent.value.json()
        assert meta.get("secure"),meta
        return meta
    first=upload_ui("original.png",photo,"image/png")
    ranged=upload_ui("resume.bin",payload,"application/octet-stream")
    seen=[]
    two.on("request",lambda req: seen.append((req.url,req.headers.get("if-none-match",""))))
    two.locator(".chat-row").filter(has_text="Bandwidth Owner").click(timeout=15000)
    expect(two.get_by_text("Data saver active",exact=False).first).to_be_visible()
    expect(two.get_by_role("button",name="Open encrypted message",exact=True)).to_have_count(2)
    assert not any(item[0].endswith("/encrypted/"+str(first["id"])) or item[0].endswith("/encrypted/"+str(ranged["id"])) for item in seen),"large ciphertext fetched automatically"
    before=len(seen)
    send_text(one,"Incremental only")
    expect(two.locator(".message-scroll").get_by_text("Incremental only",exact=True)).to_be_visible(timeout=20000)
    assert any("/messages?after=" in u for u,_ in seen[before:]),seen[before:]
    assert any("/chats?" in u and tag for u,tag in seen[before:]),seen[before:]
    two.locator(f'[data-message-id="{first["id"]}"]').get_by_role("button",name="Open encrypted message").click()
    expect(two.locator(".message-scroll img[alt='original.png']")).to_be_visible(timeout=10000)
    # First response is a valid partial range. Interrupt the following transfer;
    # then Resume must continue at the saved byte offset with If-Range.
    file_path=URL+f"/api/v1/chats/{chat}/encrypted/{ranged['id']}"
    offsets=[]
    def intercept(route):
        hdr=route.request.headers
        offsets.append((hdr.get("range"),hdr.get("if-range")))
        if len(offsets)==1:
            response=route.fetch(headers={**hdr,"range":"bytes=0-65535"})
            assert response.status==206
            route.fulfill(response=response)
        elif len(offsets)==2:
            route.abort()
        else:
            route.continue_()
    two.route(file_path,intercept)
    two.locator(f'[data-message-id="{ranged["id"]}"]').get_by_role("button",name="Open encrypted message").click()
    file=two.locator(".file-card").filter(has_text="resume.bin")
    expect(file).to_be_visible(timeout=30000)
    with two.expect_download(timeout=15000) as event:
        file.click()
    download=event.value
    with open(download.path(),"rb") as file:
        assert file.read()==payload
    assert offsets[0][0]=="bytes=0-" and offsets[1][0]=="bytes=65536-" and offsets[2][0]=="bytes=65536-" and offsets[2][1],offsets
    # Explicit original/optimized choice, locally before upload.
    two.locator('input[type="file"]').set_input_files({"name":"my-photo.png","mimeType":"image/png","buffer":photo})
    quality=two.get_by_role("combobox",name="Attachment quality")
    expect(quality).to_be_visible(timeout=15000)
    expect(quality).to_have_value("optimized")
    quality.select_option("original")
    two.get_by_role("button",name="Send",exact=True).click()
    outgoing=two.locator(".message").last
    expect(outgoing.get_by_role("button",name="Open encrypted message")).to_be_visible(timeout=45000)
    outgoing.get_by_role("button",name="Open encrypted message").click()
    original=outgoing.locator("img[alt='my-photo.png']")
    expect(original).to_be_visible(timeout=30000)
    with two.expect_download() as original_dl:
        outgoing.locator(".file-card").click()
    assert Path(original_dl.value.path()).read_bytes()==photo
    two.locator('input[type="file"]').set_input_files({"name":"smaller-photo.png","mimeType":"image/png","buffer":photo})
    expect(quality).to_have_value("optimized",timeout=15000)
    two.get_by_role("button",name="Send",exact=True).click()
    optimized=two.locator(".message").last
    expect(optimized.get_by_role("button",name="Open encrypted message")).to_be_visible(timeout=45000)
    optimized.get_by_role("button",name="Open encrypted message").click()
    image=optimized.locator("img[alt='smaller-photo.webp']")
    expect(image).to_be_visible(timeout=30000)
    with two.expect_download() as optimized_dl:
        optimized.locator(".file-card").click()
    assert Path(optimized_dl.value.path()).stat().st_size<len(photo)*0.95
    messages=p.request.get(URL+f"/api/v1/chats/{chat}/messages").json()
    assert all(m.get("secure") and not m.get("attachment") for m in messages)
    assert two.evaluate("document.documentElement.scrollWidth <= innerWidth+1"),"mobile overflow"
    browser.close()
    print("PASS: data saver, lazy media, delta sync/conditional metadata, interrupted authenticated Range resume, local optimized/original upload")
