// GO2RTC_BIN=<build> node --test --test-name-pattern='^<prefix>' tests/streams_T14.cjs
// probe: function/probe-camera/root/system:streams (write)
// cams: function/manage-streams/root/system:go2rtc-web (write)
// Playwright and FFmpeg on loopback. Each lab removes its config, media and processes.
const test = require('node:test');
const assert = require('node:assert/strict');
const {lab,until} = require('./lab_T1.cjs');

test('probe: video availability, replacement and cleanup during recording',async t=>{
    const {call,files} = await lab(t);
    const online = () => call('streams?online');
    const replace = src => call('streams?name=b&src='+encodeURIComponent(src),undefined,200,'PUT');
    await call('record?src=a',{mode:'full'});
    await until(async()=> (await call('record?src=a')).state === 'recording');
    const before = (await call('streams')).a;
    assert.deepEqual(await online(),{a:null,b:null});
    await until(async()=> (await online()).b === true);
    assert.deepEqual(await online(),{a:true,b:true});
    const after = await call('streams');
    assert.equal(after.a.producers[0].id,before.producers[0].id);
    assert.deepEqual(after.a.consumers.map(c=>c.id),before.consumers.map(c=>c.id));
    assert.ok(!after.b.consumers?.length && !after.b.producers[0].receivers);
    assert.equal((await call('record?src=a')).state,'recording');
    await replace('rtsp://127.0.0.1:1/unreachable');
    assert.equal((await online()).b,null);
    await until(async()=> (await online()).b === false);
    await replace('ffmpeg:virtual?video=testsrc2&size=320x180#video=h264');
    await until(async()=> (await online()).b === true);
    await call('record?src=a',{mode:'off'});
    await until(()=>files('a').length>0);
});

test('cams: idle RTSP video loss and recovery on the open home page',async t=>{
    const source = await lab(t,false,true);
    const {page,call} = await lab(t);
    await call('streams?name=door&src=rtsp://'+source.rtsp+'/a',undefined,200,'PUT');
    const p = await page();
    await p.goto('/');
    const row = p.locator('article[data-id=door]');
    const status = (name,timeout) => row.getByRole('img',{name,exact:true}).waitFor({timeout});
    await status('Checking',5000);
    await status('Online',15000);
    assert.ok(!(await call('streams')).door.consumers?.length);
    await source.stop();
    const start = Date.now();
    await status('Offline',45000);
    assert.ok(Date.now()-start>20000,'check should be shared between refreshes');
    await source.start();
    await status('Online',45000);
    assert.ok(!(await call('streams')).door.consumers?.length);
});

test('cams: open actions, select cameras, record and confirm deletion',async t=>{
    const {page,call,stop,start} = await lab(t);
    const p = await page();
    p.setDefaultTimeout(8000);
    await p.goto('/');
    const row = p.locator('article[data-id=a]');
    const action = name=>row.getByRole('link',{name,exact:true});
    const popup = p.waitForEvent('popup');
    await action('records').click();
    const archive = await popup;
    await archive.getByRole('heading',{name:'a',exact:true}).waitFor({timeout:5000});
    assert.equal(new URL(archive.url()).search,'?src=a');
    await archive.close();
    for (const name of ['info','probe']) {
        const response = p.waitForResponse(r=>r.request().isNavigationRequest() && r.url().includes('api/streams?src='));
        await action(name).click();
        const r = await response;
        assert.equal(new URL(r.url()).search,name === 'info' ? '?src=a' : '?src=a&video=all&audio=all&microphone&onvif');
        const result = await r.json();
        assert.ok(result.producers.length);
        if (name === 'probe') assert.ok(result.onvif);
        await p.goto('/');
    }
    await action('stream').click();
    await p.waitForURL('**/stream.html?src=a');
    await p.goto('/');
    await p.locator('#selectall').check();
    await p.getByLabel('hls',{exact:true}).uncheck();
    const full = row.getByLabel('Full record');
    assert.ok(!await full.isChecked());
    await full.check();
    const recording = row.locator('.record-state[data-state=recording]');
    await recording.waitFor({timeout:15000});
    assert.equal(await recording.innerText(),'Recording');
    assert.equal(await row.getByRole('link',{name:'Recording',exact:true}).count(),0);
    await full.uncheck();
    await until(async()=> (await call('record?src=a')).mode === 'off');
    await p.getByRole('button',{name:'stream',exact:true}).click();
    await p.waitForURL('**/stream.html?*');
    assert.equal(new URL(p.url()).searchParams.get('mode'),'webrtc,mse,mjpeg');
    assert.deepEqual(new URL(p.url()).searchParams.getAll('src').sort(),['a','b']);
    await p.goto('/');
    const button = row.getByRole('button',{name:'delete',exact:true});
    for (const value of ['b','a']) {
        const prompts = [];
        const answer = async dialog=>{
            prompts.push(dialog.type());
            await dialog.accept(dialog.type()==='prompt' ? value : undefined);
        };
        p.on('dialog',answer);
        await button.locator('svg').click();
        p.off('dialog',answer);
        assert.deepEqual(prompts,value==='a'?['prompt']:['prompt','alert']);
        if (value==='b') assert.ok((await call('streams')).a);
    }
    await row.waitFor({state:'detached'});
    assert.equal(await p.locator('.all small').innerText(),'1');
    await p.close();
    await stop();
    await start();
    assert.deepEqual(Object.keys(await call('streams')),['b']);
});

test('cams: add a temporary stream from Config and see it under Recording settings',async t=>{
    const {page,call}=await lab(t);
    const p=await page();
    p.setDefaultTimeout(7500);
    await p.goto('/config.html?src=a');
    await p.locator('#camera').waitFor();
    assert.equal(await p.locator('#title').innerText(),'a');
    await p.locator('#add summary').click();
    await p.locator('#stream').click();
    await p.locator('#stream-form [name=name]').fill('camera25');
    await p.locator('#stream-form [name=src]').fill('ffmpeg:virtual?video=testsrc2&size=320x180#video=h264');
    p.once('dialog',d=>d.accept());
    await p.locator('#stream-form button').click();
    await p.locator('tr[data-id=camera25]').waitFor();
    assert.ok((await call('streams')).camera25);
});
