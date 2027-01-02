"""Arena quality regression: real keyboard moves, reconnect, safe timeouts; disposable localhost."""
import os,time,re
from playwright.sync_api import sync_playwright,expect
URL=os.environ.get('GOCHAT_TEST_URL','http://localhost:8788')
TOKEN=os.environ['GOCHAT_TEST_SETUP_TOKEN'];assert URL.startswith(('http://localhost:','http://127.0.0.1:'))
PW='disposable arena quality password'
with sync_playwright() as pw:
    opts={'args':['--no-sandbox','--disable-dev-shm-usage']}
    if os.environ.get('CHROMIUM_PATH'):opts['executable_path']=os.environ['CHROMIUM_PATH']
    browser=pw.chromium.launch(**opts)
    cs=[browser.new_context(viewport={'width':390,'height':844},has_touch=True,is_mobile=True),browser.new_context(viewport={'width':1280,'height':850})]
    def post(c,path,body):
        resp=c.request.post(URL+'/api/v1/'+path,data=body,headers={'Origin':URL});assert resp.ok,(path,resp.status,resp.text());return resp.json()
    def state(c,room):
        resp=c.request.get(URL+'/api/v1/games/'+room);assert resp.ok,(resp.status,resp.text());return resp.json()
    ids=[post(cs[0],'setup',{'username':'qualityowner','name':'Quality Owner','password':PW,'token':TOKEN})['id']]
    ids.append(post(cs[1],'register',{'username':'qualitypeer','name':'Quality Peer','password':PW,'token':post(cs[0],'invites',{})['token']})['id'])
    chat=post(cs[0],'chats',{'kind':'direct','members':[ids[1]],'encrypted':True,'firstContact':True})['id']
    pages=[c.new_page() for c in cs];errors=[]
    for i,p in enumerate(pages):
        p.on('pageerror',lambda e: errors.append(str(e)));p.goto(URL);p.locator('.chat-row').click(timeout=15000)
    def create(kind):
        gid=post(cs[0],f'chats/{chat}/games',{'kind':kind,'players':[ids[1]]})['id'];post(cs[1],f'games/{gid}/action',{'revision':state(cs[1],gid)['revision'],'action':'accept'});return gid
    def open_board(p,title):
        p.locator('.game-invite-card').filter(has_text=title).last.get_by_role('button',name='Open game').click(timeout=15000)
        expect(p.locator('.game-board-shell')).to_be_visible(timeout=15000)
        expect(p.locator('.game-header .game-mini-art')).to_be_visible()
    def close(p):p.get_by_role('dialog',name='Games').get_by_role('button',name='Close',exact=True).click()
    gid=create('tic-tac-toe');s=state(cs[0],gid);seat=s['view']['turn'];actor_idx=next(i for i,c in enumerate(cs) if state(c,gid)['seat']==seat);p=pages[actor_idx]
    open_board(p,'Tic-tac-toe');cell=p.get_by_role('button',name='Cell 1',exact=True);expect(cell).to_be_enabled()
    pattern=re.compile(r'/api/v1/games/'+gid+r'$')
    p.route(pattern,lambda r:r.fulfill(status=503,content_type='application/json',body='{"error":"temporary_error"}'))
    p.get_by_role('dialog',name='Games').get_by_role('button',name='Refresh',exact=True).click()
    expect(p.get_by_text('Connection interrupted. Moves are paused until the board reconnects.')).to_be_visible(timeout=10000)
    expect(p.locator('.grid-cells')).to_be_visible();expect(cell).to_be_disabled()
    assert state(cs[0],gid)['revision']==s['revision']
    p.unroute(pattern);p.locator('.game-sync-banner').get_by_role('button',name='Refresh').click()
    expect(p.locator('.game-sync-banner')).to_have_count(0,timeout=10000);expect(cell).to_be_enabled()
    # Roving keyboard navigation uses the same server-authoritative legal move.
    cell.focus();cell.press('ArrowRight');expect(p.get_by_role('button',name='Cell 2',exact=True)).to_be_focused()
    p.get_by_role('button',name='Cell 2',exact=True).press('Enter')
    expect(p.locator('.tic-physical-token')).to_be_visible(timeout=15000)
    assert state(cs[0],gid)['view']['cells'][1]==seat
    p.route(pattern,lambda r:r.fulfill(status=404,content_type='application/json',body='{"error":"not_found"}'))
    p.get_by_role('dialog',name='Games').get_by_role('button',name='Refresh',exact=True).click()
    expect(p.get_by_text('This game is no longer available.')).to_be_visible(timeout=10000)
    expect(p.locator('.game-board-shell')).to_have_count(0)
    p.unroute(pattern);close(p)
    # The quiz reveal is a real server-authorized deadline transition. No
    # synthetic clock or local optimistic game state is used.
    quiz=create('quiz');q=pages[0];open_board(q,'Quiz')
    seen=[]
    q.on('request',lambda r:seen.append(r.post_data_json) if r.method=='POST' and r.url.endswith('/games/'+quiz+'/action') else None)
    deadline=time.monotonic()+45
    while time.monotonic()<deadline and state(cs[0],quiz)['view']['phase']=='answer':q.wait_for_timeout(300)
    assert state(cs[0],quiz)['view']['phase']=='reveal'
    assert sum(1 for r in seen if r.get('move',{}).get('kind')=='reveal')==1,seen
    expect(q.locator('.rg-question')).to_be_visible();assert not errors,errors
    browser.close();print('PASS: original game artwork, keyboard move, transient connection pause, permission-denial clearing, server-authorized timed reveal')
