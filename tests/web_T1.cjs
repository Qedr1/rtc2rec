const test = require('node:test');
const assert = require('node:assert/strict');
const {lab,until} = require('./lab_T1.cjs');

async function motionDevice(t){
    const device={allow:true,attempts:0};
    const server=require('node:http').createServer(async(req,res)=>{
        let body='';
        for await(const chunk of req) body+=chunk;
        const url='http://'+req.headers.host;
        let reply;
        if(body.includes('GetCapabilities')){
            reply='<GetCapabilitiesResponse><Capabilities><Events><XAddr>'+url+'/events</XAddr>'+
                '<WSPullPointSupport>true</WSPullPointSupport></Events></Capabilities></GetCapabilitiesResponse>';
        }else if(body.includes('GetEventProperties')){
            reply='<GetEventPropertiesResponse><TopicSet><VideoSource><MotionAlarm/></VideoSource></TopicSet></GetEventPropertiesResponse>';
        }else if(body.includes('CreatePullPointSubscription')){
            device.attempts++;
            reply=device.allow?'<CreatePullPointSubscriptionResponse><SubscriptionReference><Address>'+url+
                '/pull</Address></SubscriptionReference></CreatePullPointSubscriptionResponse>':'<Fault/>';
        }else if(body.includes('PullMessages')) reply='<PullMessagesResponse/>';
        else reply='<UnsubscribeResponse/>';
        res.end('<Envelope><Body>'+reply+'</Body></Envelope>');
    });
    server.listen(0,'127.0.0.1');
    await require('node:events').once(server,'listening');
    t.after(()=>server.close());
    device.address='onvif://127.0.0.1:'+server.address().port;
    return device;
}

test('index: record and viewer checkboxes are independent across refreshes',async t=>{
    const {call,page}=await lab(t);
    const p=await page();
    await p.goto('/');
    const row=p.locator('article[data-id=a]');
    const full=row.getByLabel('Full record');
    const motion=row.getByLabel('Motion detect only');
    await p.locator('#selectall').check();
    assert.equal(await full.isChecked({timeout:3000}),false);
    assert.ok(await motion.isHidden());
    await full.check();
    await until(async()=> (await call('record?src=a')).state==='recording');
    await p.locator('#selectall').uncheck();
    await p.reload();
    await until(()=>full.isChecked());
    assert.ok(await motion.isHidden());
    const device=await motionDevice(t);
    await call('record?src=a',{onvif:device.address});
    await until(()=>motion.isVisible());
    for(let i=0;i<5;i++) assert.equal((await call('record?probe')).a.motion_available,true);
    assert.equal(device.attempts,1);
    await motion.check();
    await until(async()=> (await call('record?src=a')).onvif_state==='connected');
    const waiting=row.locator('.record-state[data-state=waiting]');
    await waiting.waitFor({timeout:5000});
    assert.equal(await waiting.innerText(),'Waiting');
    assert.equal(await row.getByRole('link',{name:'Waiting',exact:true}).count(),0);
    await until(async()=> !await full.isChecked());
    await until(()=>motion.isVisible());
    await motion.uncheck();
    await until(async()=> (await call('record?src=a')).mode==='off');
    await until(()=>motion.isVisible());
    device.allow=false;
    const result=await call('streams?src=a&video=all&audio=all&onvif');
    assert.equal(result.onvif.available,true);
    assert.equal(result.onvif.subscribed,false);
    await until(()=>motion.isHidden());
    assert.ok(await full.isEnabled());
    device.allow=true;
    await call('streams?src=a&video=all&audio=all&onvif');
    await until(()=>motion.isVisible());
    await call('record?src=a',{onvif:'onvif://127.0.0.1:1'});
    await until(()=>motion.isHidden());
    // A saved motion mode must still be stoppable if the subscription fails.
    await call('record?src=a',{mode:'motion'});
    await until(async()=> (await call('record?src=a')).onvif_state==='error');
    await row.getByRole('button',{name:'Stop motion recording'}).click({timeout:5000});
    await until(async()=> (await call('record?src=a')).mode==='off');
    assert.ok(await motion.isHidden());
    await p.locator('#selectall').check();
    await p.getByRole('button',{name:'stream',exact:true}).click();
    await p.waitForURL('**/stream.html?*');
    assert.deepEqual(new URL(p.url()).searchParams.getAll('src').sort(),['a','b']);
});

test('record page: edit defaults, override, clear and probe',async t=>{
    const {page,root,call}=await lab(t);
    const p=await page();
    await p.goto('/');
    await p.getByRole('link',{name:'Config',exact:true}).click({timeout:3000});
    await p.locator('#recording summary').click();
    assert.deepEqual(await p.locator('#defaults [data-record-group] h2').allTextContents(),['Storage','Full record','Motion Detect Records']);
    assert.deepEqual(await p.locator('#defaults [data-record-group=storage] label').allTextContents(),['Archive root','Retention (hours)']);
    assert.deepEqual(await p.locator('#defaults [data-record-group=full] label').allTextContents(),['File duration (minutes)']);
    assert.deepEqual(await p.locator('#defaults [data-record-group=motion] label').allTextContents(),['Before motion (seconds)','After last motion (seconds)']);
    await until(async()=>await p.locator('#root').inputValue()===root);
    await p.locator('#root').fill(root+'/archive');
    await p.locator('#prebuffer').fill('6');
    await p.locator('#defaults button[type=submit]').click();
    await until(async()=> (await call('record/config')).root===root+'/archive');
    await p.locator('tr[data-id=a] button').click();
    assert.deepEqual(await p.locator('#camera [data-record-group] h2').allTextContents(),['Full record','Motion Detect Records']);
    assert.deepEqual(await p.locator('#camera [data-record-group=full] label').allTextContents(),['File duration (minutes)']);
    assert.deepEqual(await p.locator('#camera [data-record-group=motion] label').allTextContents(),['Before motion (seconds)','After last motion (seconds)']);
    await p.locator('#camera-prebuffer').fill('4');
    await p.locator('#camera button[type=submit]').click();
    await until(async()=> (await call('record?src=a')).effective.prebuffer==='4s');
    await p.reload();
    await p.locator('#recording summary').click();
    await p.locator('tr[data-id=a] button').click();
    assert.equal(await p.locator('#camera-prebuffer').inputValue(),'4');
    await p.locator('#inherit').click();
    await p.locator('#camera button[type=submit]').click();
    await until(async()=> (await call('record?src=a')).effective.prebuffer==='6s');
    await p.locator('#probe').click();
    await p.locator('#probe-result').filter({hasText:/error/i}).waitFor();
    const option=p.locator('#mode option[value=motion]');
    assert.ok(await option.evaluate(o=>o.hidden && o.disabled));
    const device=await motionDevice(t);
    await p.locator('#address').fill(device.address.slice('onvif://'.length));
    await p.locator('#camera button[type=submit]').click();
    await until(()=>option.evaluate(o=>!o.hidden && !o.disabled));
});

test('live: default ONVIF address, explicit port and reset on an RTSP camera', {
    skip: !process.env.RECORD_SECOND || !process.env.RECORD_RTSP || !process.env.RECORD_ONVIF || !!process.env.RECORD_SECOND_ONVIF
},async t=>{
    const {page,call}=await lab(t,true);
    const p=await page();
    p.setDefaultTimeout(10000);
    const host=new URL(process.env.RECORD_SECOND).hostname;
    await p.goto('/config.html');
    await p.locator('#recording summary').click();
    await p.locator('tr[data-id=other] button').click();
    const address=p.locator('#address');
    const option=p.locator('#mode option[value=motion]');
    const check=async(port,subscribed)=>{
        assert.equal(await address.inputValue(),host+':'+port);
        await p.locator('#probe').click();
        const result=p.locator('#probe-result');
        await result.filter({hasText:'"subscribed"'}).waitFor();
        const {onvif}=JSON.parse(await result.textContent());
        assert.equal(onvif.address,host+':'+port);
        assert.equal(onvif.subscribed,subscribed);
        await until(()=>option.evaluate((o,enabled)=>o.hidden===!enabled && o.disabled===!enabled,subscribed));
    };
    const save=async value=>{
        await address.fill(value);
        await p.getByRole('button',{name:'Save camera'}).click();
        await p.locator('#camera output').filter({hasText:'Saved'}).waitFor();
    };
    await until(()=>option.evaluate(o=>!o.hidden && !o.disabled));
    await check(8899,true);
    await save(host+':1');
    await check(1,false);
    await save('');
    await check(8899,true);
    await call('record?src=other',{mode:'motion'});
    await until(async()=> (await call('record?src=other')).onvif_state==='connected');
    await call('record?src=other',{mode:'off'});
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
    await p.getByRole('link',{name:'Config',exact:true}).click();
    await p.locator('#recording summary').click();
    await until(async()=>await p.locator('#root').inputValue()===root);
    let otherMotion;
    for(const name of ['camera','other']){
        const result=await call('streams?src='+name+'&video=all&audio=all&onvif');
        const media=result.producers.flatMap(item=>item.medias);
        assert.match(media.join(),/H265/i);
        assert.match(media.join(),/PCMA/i);
        console.log(name,media,result.onvif);
        if(name==='camera') assert.ok(result.onvif.subscribed);
        else otherMotion=result.onvif.subscribed;
    }
    await p.locator('#root').fill(dir);
    await p.locator('#segment').fill('0.1');
    await p.locator('#defaults button[type=submit]').click();
    await until(async()=> (await call('record/config')).root===dir);
    await p.goto('/');
    const row=name=>p.locator('article[data-id='+name+']');
    const full=row('other').getByLabel('Full record');
    const motion=row('camera').getByLabel('Motion detect only');
    const status=name=>call('record?src='+name);
    await until(()=>motion.isVisible());
    await until(async()=>await row('other').getByLabel('Motion detect only').isVisible()===otherMotion);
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

test('record page: global retention preview, errors and persistence',async t=>{
    const {page,call}=await lab(t);
    const p=await page();
    p.setDefaultTimeout(5000);
    await p.goto('/config.html');
    await p.locator('#recording summary').click();
    const input=p.getByLabel('Retention (hours)',{exact:true});
    const preview=p.locator('#retention-preview');
    await until(async()=>await preview.textContent()==='168 hours (7 days)');
    assert.equal(await input.inputValue(),'24*7');
    await input.fill('24 / 0');
    await p.getByRole('button',{name:'Save defaults'}).click();
    await p.locator('#defaults output.error').waitFor();
    assert.equal((await call('record/config')).retention,'24*7');
    await input.fill('0');
    await until(async()=>await preview.textContent()==='Cleanup disabled');
    await input.fill('24*30');
    await input.fill('(5 + 2) * 12');
    await until(async()=>await preview.textContent()==='84 hours (3.5 days)');
    await p.getByRole('button',{name:'Save defaults'}).click();
    await p.locator('#defaults output').filter({hasText:'Saved'}).waitFor();
    await p.reload();
    await p.locator('#recording summary').click();
    await until(async()=>await input.inputValue()==='(5 + 2) * 12');
    assert.equal((await call('record/config')).retention,'(5 + 2) * 12');
});
