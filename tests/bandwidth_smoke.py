"""Disposable local GoChat only: adaptive media, interrupted range download, delta sync."""
import struct
import zlib
import os
import random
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
    def upload(ctx,chat,name,payload,mime,client):
        r=ctx.request.post(URL+f"/api/v1/chats/{chat}/files",multipart={"clientId":client,"kind":"file","body":"","file":{"name":name,"mimeType":mime,"buffer":payload}},headers={"Origin":URL})
        assert r.ok,(r.status,r.text())
        return r.json()
    owner=post(p,"setup",{"username":"bandwidthowner","name":"Bandwidth Owner","password":"disposable password here","token":TOKEN})
    token=post(p,"invites",{})["token"]
    member=post(q,"register",{"username":"bandwidthmember","name":"Bandwidth Member","password":"another disposable password","token":token})
    chat=post(p,"chats",{"kind":"direct","encrypted":False,"members":[member["id"]]})["id"]
    original_msg=post(p,f"chats/{chat}/messages",{"body":"Initial history","clientId":"bandwidth-history-01"})
    pixels=random.Random(42).randbytes(800*800*3)
    def chunk(name,data): return struct.pack(">I",len(data))+name+data+struct.pack(">I",zlib.crc32(name+data)&0xffffffff)
    photo=b"\x89PNG\r\n\x1a\n"+chunk(b"IHDR",struct.pack(">IIBBBBB",800,800,8,2,0,0,0))+chunk(b"IDAT",zlib.compress(b"".join(b"\0"+pixels[i:i+2400] for i in range(0,len(pixels),2400))))+chunk(b"IEND",b"")
    first=upload(p,chat,"original.png",photo,"image/png","bandwidth-picture-01")
    payload=random.Random(44).randbytes(250000)
    ranged=upload(p,chat,"resume.bin",payload,"application/octet-stream","bandwidth-resume-01")
    q.add_init_script("localStorage.setItem('gochat-bandwidth-v1','on')")
    one=p.new_page();two=q.new_page()
    seen=[]
    two.on("request",lambda req: seen.append((req.url,req.headers.get("if-none-match",""))))
    one.goto(URL);two.goto(URL)
    two.locator(".chat-row").filter(has_text="Bandwidth Owner").click(timeout=15000)
    expect(two.get_by_text("Data saver active",exact=False).first).to_be_visible()
    expect(two.get_by_role("button",name="Load media",exact=False)).to_be_visible()
    assert not any("/attachments/" in item[0] for item in seen),"media fetched automatically"
    before=len(seen)
    fresh=post(p,f"chats/{chat}/messages",{"body":"Incremental only","clientId":"bandwidth-history-02"})
    expect(two.locator(".message-scroll").get_by_text("Incremental only",exact=True)).to_be_visible(timeout=20000)
    assert any("/messages?after=" in u for u,_ in seen[before:]),seen[before:]
    assert any("/chats?" in u and tag for u,tag in seen[before:]),seen[before:]
    two.get_by_role("button",name="Load media",exact=False).click()
    expect(two.locator(".message-scroll img[alt='original.png']")).to_be_visible(timeout=10000)
    # First response is a valid partial range. Interrupt the following transfer;
    # then Resume must continue at the saved byte offset with If-Range.
    file_path=URL+f"/api/v1/chats/{chat}/attachments/"+ranged["attachment"]["id"]+"?download=1"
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
    two.locator(".file-card").filter(has_text="resume.bin").click()
    expect(two.get_by_role("button",name="Resume download",exact=True)).to_be_visible(timeout=15000)
    with two.expect_download(timeout=15000) as event:
        two.get_by_role("button",name="Resume download",exact=True).click()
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
    expect(two.locator(".message-scroll").get_by_text("my-photo.png",exact=True)).to_be_visible(timeout=20000)
    messages=p.request.get(URL+f"/api/v1/chats/{chat}/messages").json()
    sent=next(m["attachment"] for m in messages if m.get("attachment",{}).get("name")=="my-photo.png")
    assert sent["size"]==len(photo)
    two.locator('input[type="file"]').set_input_files({"name":"smaller-photo.png","mimeType":"image/png","buffer":photo})
    expect(quality).to_have_value("optimized",timeout=15000)
    two.get_by_role("button",name="Send",exact=True).click()
    expect(two.locator(".message-scroll").get_by_text("smaller-photo.webp",exact=True)).to_be_visible(timeout=20000)
    messages=p.request.get(URL+f"/api/v1/chats/{chat}/messages").json()
    chosen=next(m["attachment"] for m in messages if m.get("attachment",{}).get("name")=="smaller-photo.webp")
    assert chosen["size"]<len(photo)*0.95
    assert two.evaluate("document.documentElement.scrollWidth <= innerWidth+1"),"mobile overflow"
    browser.close()
    print("PASS: data saver, lazy media, delta sync/conditional metadata, interrupted authenticated Range resume, local optimized/original upload")
