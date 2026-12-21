const test = require('node:test');
const assert = require('node:assert/strict');
const {lab,until} = require('./lab_T1.cjs');

test('index: record and viewer checkboxes are independent across refreshes',async t=>{
    const {call,page}=await lab(t);
    const p=await page();
    await p.goto('/');
    const row=p.locator('tr[data-id=a]');
    const full=row.getByLabel('Full record');
    const motion=row.getByLabel('Motion detect only');
    await p.locator('#selectall').check();
    assert.equal(await full.isChecked({timeout:3000}),false);
    await full.check();
    await until(async()=> (await call('record?src=a')).state==='recording');
    await p.locator('#selectall').uncheck();
    await p.reload();
    await until(()=>full.isChecked());
    await motion.check();
    await until(async()=> (await call('record?src=a')).mode==='motion');
    await until(async()=> !await full.isChecked());
    await motion.uncheck();
    await until(async()=> (await call('record?src=a')).mode==='off');
    await p.locator('#selectall').check();
    await p.getByRole('button',{name:'stream',exact:true}).click();
    await p.waitForURL('**/stream.html?*');
    assert.deepEqual(new URL(p.url()).searchParams.getAll('src').sort(),['a','b']);
});

test('record page: edit defaults, override, clear and probe',async t=>{
    const {page,root,call}=await lab(t);
    const p=await page();
    await p.goto('/');
    await p.getByRole('link',{name:'record',exact:true}).click({timeout:3000});
    await p.locator('#root').fill(root+'/archive');
    await p.locator('#prebuffer').fill('6');
    await p.locator('#defaults button[type=submit]').click();
    await until(async()=> (await call('record/config')).root===root+'/archive');
    await p.locator('tr[data-id=a] button').click();
    await p.locator('#camera-prebuffer').fill('4');
    await p.locator('#camera button[type=submit]').click();
    await until(async()=> (await call('record?src=a')).effective.prebuffer==='4s');
    await p.reload();
    await p.locator('tr[data-id=a] button').click();
    assert.equal(await p.locator('#camera-prebuffer').inputValue(),'4');
    await p.locator('#inherit').click();
    await p.locator('#camera button[type=submit]').click();
    await until(async()=> (await call('record?src=a')).effective.prebuffer==='6s');
    await p.locator('#probe').click();
    await p.locator('#probe-result').filter({hasText:/error/i}).waitFor();
});

test('live: operate two cameras through Record, view together and restart', {
    skip: !process.env.RECORD_SECOND || !process.env.RECORD_RTSP || !process.env.RECORD_ONVIF
}, async t=>{
    const fs = require('node:fs');
    const {inspect} = require('./lab_T1.cjs');
    const {page,call,start,stop,root,files}=await lab(t,true);
    const dir=root+'/archive';
    const p=await page();
    await p.goto('/');
    await p.getByRole('link',{name:'record',exact:true}).click();
    await until(async()=>await p.locator('#root').inputValue()===root);
    for(const name of ['camera','other']){
        const result=await call('streams?src='+name+'&video=all&audio=all&onvif');
        const media=result.producers.flatMap(item=>item.medias);
        assert.match(media.join(),/H265/i);
        assert.match(media.join(),/PCMA/i);
        console.log(name,media,result.onvif);
        if(name==='camera') assert.ok(result.onvif.subscribed);
    }
    await p.locator('#root').fill(dir);
    await p.locator('#segment').fill('0.1');
    await p.locator('#defaults button[type=submit]').click();
    await until(async()=> (await call('record/config')).root===dir);
    await p.goto('/');
    const row=name=>p.locator('tr[data-id='+name+']');
    const full=row('other').getByLabel('Full record');
    const motion=row('camera').getByLabel('Motion detect only');
    const status=name=>call('record?src='+name);
    await full.check();
    await until(async()=> (await status('other')).state==='recording');
    await motion.check();
    await until(async()=> (await status('camera')).onvif_state==='connected');
    for(const name of ['other','camera']) await row(name).locator('.viewer').check();
    await p.getByRole('button',{name:'stream',exact:true}).click();
    await p.waitForURL('**/stream.html?*');
    await until(()=>files('other',dir).length>=3,30000);
    const tiles=await p.locator('video').evaluateAll(vs=>vs.map(v=>[v.clientWidth,v.clientHeight,v.videoWidth,v.videoHeight]));
    console.log('tiles',tiles);
    assert.equal(tiles.length,2);
    assert.ok(tiles.every(t=>t[2]>0 && t[3]>0),'Both HEVC streams must be playing');
    assert.deepEqual(tiles[0].slice(0,2),tiles[1].slice(0,2));
    assert.ok(tiles[0][0]>0 && tiles[0][1]>0);
    assert.ok(await p.evaluate(()=>document.body.scrollHeight<=innerHeight+1 && document.body.scrollWidth<=innerWidth+1));
    for (const file of files('other',dir).slice(0,2)){
        const video=inspect(file,'hevc',true);
        assert.ok(+video.duration>5.5 && +video.duration<9);
    }
    await p.goto('about:blank');
    await stop();
    await start();
    assert.equal((await call('record/config')).root,dir);
    await until(async()=> (await status('camera')).onvif_state==='connected');
    await until(async()=> (await status('other')).state==='recording');
    await p.goto('/');
    await until(async()=>await full.isChecked() && await motion.isChecked());
    await full.uncheck();
    await motion.uncheck();
    await until(async()=> (await status('other')).state==='off' && (await status('camera')).state==='off');
    const sizes=()=>['other','camera'].flatMap(n=>files(n,dir).map(f=>fs.statSync(f).size));
    const before=sizes();
    await until(async()=>{
        const streams=await call('streams');
        return ['other','camera'].every(n=>!streams[n].consumers?.length);
    });
    assert.deepEqual(sizes(),before);
});
