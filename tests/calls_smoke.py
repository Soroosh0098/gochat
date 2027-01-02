"""Disposable local GoChat only: real browser-to-browser WebRTC fake media test."""
import os
import re
from playwright.sync_api import sync_playwright, expect

URL=os.environ.get("GOCHAT_TEST_URL","http://localhost:8791")
TOKEN=os.environ["GOCHAT_TEST_SETUP_TOKEN"]
SIGNAL_ONLY=os.environ.get("GOCHAT_CALLS_SIGNALING_ONLY")=="1"
if not URL.startswith(("http://localhost:","http://127.0.0.1:")):
    raise SystemExit("Local test instances only")

INIT = """
(() => {
  window.__callPeers = [];
  window.__mediaRequests = 0;
  window.__displayRequests = 0;
  const NativePC = window.RTCPeerConnection;
  window.RTCPeerConnection = class extends NativePC {
    constructor(...args){ super(...args); window.__callPeers.push(this); }
  };
  const getMedia = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
  navigator.mediaDevices.getUserMedia = (...args) => { window.__mediaRequests++; return getMedia(...args); };
})();
"""

with sync_playwright() as pw:
    launch={"args":["--no-sandbox","--use-fake-device-for-media-stream","--use-fake-ui-for-media-stream","--disable-features=WebRtcHideLocalIpsWithMdns","--autoplay-policy=no-user-gesture-required"]}
    if os.environ.get("CHROMIUM_PATH"): launch["executable_path"]=os.environ["CHROMIUM_PATH"]
    browser=pw.chromium.launch(**launch)
    if SIGNAL_ONLY:
        # This mode is explicit because restricted Linux test computers may
        # deny network interface enumeration, giving Chromium zero ICE
        # candidates. Do not equate signaling assertions with real RTP.
        INIT += """
        (() => {
          const fakeDisplay = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
          navigator.mediaDevices.getDisplayMedia = () => {
            window.__displayRequests++;
            return fakeDisplay({audio:false,video:true});
          };
        })();
        """
    pages=[]
    errors=[]
    for i in range(3):
        ctx=browser.new_context(viewport={"width":1280 if i==0 else 390,"height":920 if i==0 else 844},permissions=["microphone","camera"])
        ctx.add_init_script(INIT)
        p=ctx.new_page()
        p.on("pageerror",lambda e: errors.append(str(e)))
        pages.append(p)
    p,q,z=pages
    def post(page,path,body,status=200):
        r=page.request.post(URL+"/api/v1/"+path,data=body,headers={"Origin":URL})
        assert r.status==status,(path,r.status,r.text())
        return r.json()
    setup=post(p,"setup",{"username":"callowner","name":"Call Owner","password":"a disposable test password","token":TOKEN})
    for page,name in [(q,"callmember"),(z,"callthird")]:
        token=post(p,"invites",{},201)["token"]
        post(page,"register",{"username":name,"name":name,"password":"another disposable password","token":token})
    direct=post(p,"chats",{"kind":"direct","members":["callmember"]},201)["id"]
    for page in pages:
        page.goto(URL)
        expect(page.get_by_role("heading",name="Messages")).to_be_visible(timeout=20000)
        assert page.evaluate("window.__mediaRequests")==0,"media acquired without user action"
    p.locator(".chat-row").filter(has_text="callmember").click()
    p.get_by_role("button",name="Voice or video call").click()
    p.get_by_role("button",name="Video call",exact=True).click()
    expect(q.get_by_role("dialog",name="Incoming call")).to_be_visible(timeout=15000)
    assert q.evaluate("window.__mediaRequests")==0,"incoming invitation auto-acquired media"
    assert z.get_by_role("dialog",name="Incoming call").count()==0,"outsider saw invitation"
    q.get_by_role("button",name="Accept video").click()
    for page in (p,q):
        expect(page.get_by_role("dialog",name="Active call")).to_be_visible(timeout=15000)
        if SIGNAL_ONLY:
            page.wait_for_function("""() => window.__callPeers.some(pc=>pc.signalingState==='stable'&&pc.localDescription&&pc.remoteDescription&&pc.getSenders().some(s=>s.track?.kind==='audio'&&s.track.readyState==='live')&&pc.getSenders().some(s=>s.track?.kind==='video'&&s.track.readyState==='live'))""",timeout=30000)
        else:
            page.wait_for_function("() => window.__callPeers.some(pc => pc.connectionState === 'connected')",timeout=30000)
            # A real inbound RTP stream (not just a signaling or UI mock).
            page.wait_for_function("""async () => {
          for(const pc of window.__callPeers){
            const r=await pc.getStats();const stats=[...r.values()];
            if(stats.some(s=>s.type==='inbound-rtp'&&(s.kind==='audio'||s.mediaType==='audio')&&s.bytesReceived>0)
             &&stats.some(s=>s.type==='inbound-rtp'&&(s.kind==='video'||s.mediaType==='video')&&s.bytesReceived>0))return true;
          }
          return false;
        }""",timeout=30000)
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth+1"),"call UI overflow"
    p.get_by_role("button",name="Mute microphone").click()
    expect(p.get_by_role("button",name="Unmute microphone")).to_be_visible()
    p.get_by_role("button",name="Unmute microphone").click()
    p.get_by_role("button",name="Stop camera").click()
    expect(p.get_by_role("button",name="Start camera")).to_be_visible()
    p.get_by_role("button",name="Start camera").click()
    expect(p.get_by_role("button",name="Stop camera")).to_be_visible()
    if SIGNAL_ONLY:
        assert p.evaluate("window.__displayRequests")==0
        p.get_by_role("button",name="Share screen").click()
        expect(p.get_by_role("button",name="Stop sharing screen")).to_be_visible(timeout=10000)
        assert p.evaluate("window.__displayRequests")==1
        expect(p.get_by_role("button",name="Start camera")).to_be_disabled()
        p.get_by_role("button",name="Stop sharing screen").click()
        expect(p.get_by_role("button",name="Start camera")).to_be_enabled()
    p.get_by_role("button",name="Minimize call").click()
    expect(p.get_by_role("button",name="Expand call")).to_be_visible()
    p.get_by_role("button",name="Expand call").click()
    expect(p.get_by_role("dialog",name="Active call")).to_be_visible()
    p.get_by_role("button",name="End call",exact=True).click()
    expect(q.get_by_role("dialog",name="Active call")).to_be_hidden(timeout=12000)
    for page in (p,q):
        assert page.evaluate("window.__callPeers.every(pc => pc.connectionState==='closed')"),"media peer left open"
    # Create a group with 3 accounts and accept as audio-only on both peers.
    group=post(p,"chats",{"kind":"group","title":"Call Team","members":["callmember","callthird"]},201)
    p.reload()
    p.locator(".chat-row").filter(has_text="Call Team").click()
    p.get_by_role("button",name="Voice or video call").click()
    p.get_by_role("button",name="Voice call",exact=True).click()
    for page in (q,z):
        expect(page.get_by_role("dialog",name="Incoming call")).to_be_visible(timeout=15000)
        page.get_by_role("button",name="Accept audio").click()
    for page in pages:
        expect(page.get_by_role("dialog",name="Active call")).to_be_visible(timeout=15000)
        if SIGNAL_ONLY:
            page.wait_for_function("""() => window.__callPeers.filter(pc=>pc.signalingState==='stable'&&pc.localDescription&&pc.remoteDescription).length===2""",timeout=40000)
        else:
            page.wait_for_function("""async () => {
          const pcs=window.__callPeers.filter(pc=>pc.connectionState==='connected');
          if(pcs.length!==2)return false;
          for(const pc of pcs){const r=await pc.getStats();if(![...r.values()].some(s=>s.type==='inbound-rtp'&&(s.kind==='audio'||s.mediaType==='audio')&&s.bytesReceived>0))return false;}
          return true;
        }""",timeout=40000)
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth+1")
    # Leaving a group call preserves the other two connected peers.
    z.get_by_role("button",name="End call",exact=True).click()
    for page in (p,q):
        if SIGNAL_ONLY:
            page.wait_for_function("() => window.__callPeers.filter(pc=>pc.signalingState==='stable'&&pc.localDescription&&pc.remoteDescription).length===1",timeout=12000)
        else:
            page.wait_for_function("() => window.__callPeers.filter(pc=>pc.connectionState==='connected').length===1",timeout=12000)
    p.get_by_role("button",name="End call",exact=True).click()
    expect(q.get_by_role("dialog",name="Active call")).to_be_hidden(timeout=12000)
    assert not errors,errors
    browser.close()
    if SIGNAL_ONLY:
        print("PASS: direct/group WebRTC SDP negotiation, live fake local microphone/camera, explicit fake display replacement, permission gating, group leave and mobile layout. RTP NOT VERIFIED in signaling-only mode.")
    else:
        print("PASS: direct A/V and three-account audio mesh, real inbound RTP, permission gating, camera/mic controls, minimize, group leave, mobile layout")
