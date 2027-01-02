"""Optional visual qualification of all 17 games at three sizes. Local disposable fixture only.
Run with GOCHAT_TEST_URL, GOCHAT_TEST_SETUP_TOKEN, VISUAL_OUTPUT, optional CHROMIUM_PATH.
"""
import os,time,json,pathlib
from playwright.sync_api import sync_playwright,expect
URL=os.environ['GOCHAT_TEST_URL']; assert URL.startswith(('http://localhost:','http://127.0.0.1:'))
TOKEN=os.environ['GOCHAT_TEST_SETUP_TOKEN']; output=pathlib.Path(os.environ['VISUAL_OUTPUT']); output.mkdir(parents=True,exist_ok=True)
GAMES=[('tic-tac-toe','Tic-tac-toe',2),('connect-four','Connect four',2),('backgammon','Backgammon',2),('hokm','Hokm',4),('snakes','Snakes & ladders',5),('haft','Haft Khabis',5),('poker',"Texas Hold'em",5),('chess','Chess',2),('checkers','Checkers',2),('battleship','Battleship',2),('dots','Dots & Boxes',4),('ludo','Ludo',4),('dominoes','Dominoes',4),('mafia','Mafia',12),('pictionary','Pictionary',10),('quiz','Quiz',8),('scattergories','Scattergories',8)]
with sync_playwright() as pw:
    browser=pw.chromium.launch(executable_path=os.environ.get('CHROMIUM_PATH'),args=['--no-sandbox','--disable-dev-shm-usage'])
    cs=[browser.new_context(viewport={'width':1440,'height':900}) for _ in range(12)]
    def post(c,path,body):
        r=c.request.post(URL+'/api/v1/'+path,data=body,headers={'Origin':URL}); assert r.ok,(path,r.status,r.text()); return r.json()
    def state(c,room):
        r=c.request.get(URL+'/api/v1/games/'+room);assert r.ok;return r.json()
    ids=[post(cs[0],'setup',{'username':'visualowner','name':'Aria','password':'disposable test password','token':TOKEN})['id']]
    names=['Nima','Sahar','Roya','Parsa','Negin','Amir','Darya','Kian','Laleh','Bahar','Ramin']
    for i,c in enumerate(cs[1:],1):
        if i==9: time.sleep(61)
        tok=post(cs[0],'invites',{})['token'];ids.append(post(c,'register',{'username':f'visualplayer{i:02}','name':names[i-1],'password':'disposable test password','token':tok})['id'])
    chat=post(cs[0],'chats',{'kind':'group','title':'Design laboratory','members':ids[1:],'encrypted':False})['id']
    p=cs[0].new_page();p.goto(URL);p.locator('.chat-row').filter(has_text='Design laboratory').click()
    if os.environ.get('VISUAL_THEME')=='dark': p.get_by_role('button',name='Appearance').first.click()
    errors=[];p.on('pageerror',lambda e:errors.append(str(e)));data=[]
    for kind,title,count in GAMES:
        if (output/f'{kind}-landscape.png').exists(): continue
        room=post(cs[0],f'chats/{chat}/games',{'kind':kind,'players':ids[1:count]})['id']
        for c in cs[1:count]:post(c,f'games/{room}/action',{'revision':state(c,room)['revision'],'action':'accept'})
        expect(p.locator('.game-invite-card').filter(has_text=title).last).to_be_visible(timeout=15000)
        p.locator('.game-invite-card').filter(has_text=title).last.get_by_role('button',name='Open game').click(timeout=15000)
        expect(p.locator('.game-board-shell')).to_be_visible(timeout=15000)
        for layout,w,h in [('desktop',1440,900),('portrait',390,844),('landscape',844,390)]:
            p.set_viewport_size({'width':w,'height':h}); p.wait_for_timeout(200)
            metrics=p.locator('.game-content').evaluate('e=>({w:e.clientWidth,scrollWidth:e.scrollWidth,h:e.clientHeight,scrollHeight:e.scrollHeight,overflow:e.scrollWidth>e.clientWidth+3})')
            assert not metrics['overflow'],(kind,layout,metrics)
            selector={'tic-tac-toe':'.grid-cells','connect-four':'.grid-cells','backgammon':'.bg-table','snakes':'.snake-board','chess':'.strategy-frame','checkers':'.strategy-frame','ludo':'.ludo-board','dots':'.dots-board','battleship':'.battle-ocean.battle-mobile-show'}.get(kind)
            if layout=='landscape' and selector:
                box=p.locator(selector).first.bounding_box(); assert box and box['y']>=-2 and box['y']+box['height']<=h+3,(kind,layout,box)
            p.screenshot(path=str(output/f'{kind}-{layout}.png'),animations='disabled')
            data.append({'kind':kind,'layout':layout,**metrics})
        p.set_viewport_size({'width':1440,'height':900});p.get_by_role('dialog',name='Games').get_by_role('button',name='Close',exact=True).click()
        print('CAPTURED',kind,flush=True)
    (output/'metrics.json').write_text(json.dumps(data,indent=2)); assert not errors,errors
    browser.close()
