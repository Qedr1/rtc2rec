// View recordings (read) — node --test tests/history_T3.cjs
// FIREFOX with RECORD_RTSP and RECORD_SECOND also checks both HEVC cameras.
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {lab,until}=require('./lab_T1.cjs');

async function history(t,name,mode){
    const live=['camera','other'].includes(name);
    const {call,files,page,root}=await lab(t,live);
    const p=await page();
    await p.goto('/');
    const link=p.locator('tr[data-id="'+name+'"]').getByRole('link',{name:'records',exact:true});
    const [tab]=await Promise.all([p.waitForEvent('popup',{timeout:6000}),link.click({timeout:5000})]);
    await tab.getByText('No recordings').waitFor({timeout:5000});
    const record='record?src='+name;
    await call(record,{mode:'full'});
    const file=await until(()=>files(name).find(f=>fs.statSync(f).size>50000));
    const parts=path.relative(path.join(root,name),file).split(path.sep);
    const base=parts.pop();
    const stamp=base.slice(0,19);
    const text=stamp.slice(0,10).split('-').reverse().join('.')+' '+stamp.slice(11).replaceAll('-',':');
    await tab.reload();
    for(const part of parts) await tab.locator('#entries').getByRole('link',{name:part,exact:true}).click({timeout:5000});
    const tile=tab.getByRole('button',{name:new RegExp(text)});
    await tile.getByText('Recording').waitFor({timeout:5000});
    await tab.waitForFunction(()=>document.querySelector('canvas')?.dataset.ready==='true',null,{timeout:15000});
    const canvas=await tile.locator('canvas').evaluate(c=>[c.width,c.height,
        new Set(c.getContext('2d').getImageData(0,0,512,512).data).size]);
    assert.deepEqual(canvas.slice(0,2),[512,512]);
    assert.ok(canvas[2]>8);
    await tab.setViewportSize({width:375,height:812});
    assert.ok(await tab.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
    await tab.setViewportSize({width:1280,height:800});
    assert.equal((await tile.boundingBox()).width,512);
    if(mode) await tab.evaluate(m=>{const el=document.querySelector('dialog video-stream');el.mode=m;},mode);
    const play=async()=>{
        await tile.click();
        await tab.waitForFunction(()=>{const v=document.querySelector('dialog video');return v?.videoWidth>0&&v.currentTime>0.25;},null,{timeout:18000});
        const protocol=await tab.locator('dialog .mode').innerText();
        if(mode) assert.equal(protocol,mode==='webrtc'?'RTC':mode.toUpperCase());
        console.log(name,protocol,await tab.locator('dialog video').evaluate(v=>[v.videoWidth,v.videoHeight]));
    };
    await play();
    const size=fs.statSync(file).size;
    await until(()=>fs.statSync(file).size>size);
    await call(record,{mode:'off'});
    await tab.waitForFunction(()=>document.querySelector('.badge')?.hidden,null,{timeout:7000});
    await until(async()=>!(await call('streams'))[name].consumers?.length);
    const close=async()=>{
        await tab.keyboard.press('Escape');
        await tab.waitForFunction(()=>{
            const e=document.querySelector('dialog video-stream');
            return !e.closest('dialog').open&&!e.ws&&!e.pc&&!e.video.srcObject&&!e.video.hasAttribute('src');
        },null,{timeout:3000});
    };
    await close();
    await play();
    if(mode==='mse'){
        const paused=await tab.locator('dialog video').evaluate(v=>{
            v.pause();
            const at=v.currentTime;
            document.dispatchEvent(new Event('visibilitychange'));
            return v.paused && v.currentTime===at;
        });
        assert.ok(paused,'returning to the tab must preserve pause and position');
    }
    assert.ok(!(await call('streams'))[name].consumers?.length);
    await close();
    await tab.locator('#crumbs a').first().click();
    await tab.locator('#entries a').first().waitFor({timeout:5000});
    assert.equal(await tab.locator('canvas').count(),0);
}

for(const mode of (process.env.FIREFOX ? ['mse'] : ['mse','webrtc','hls'])) test('@visual archive '+mode,t=>history(t,'a',mode));
if(process.env.FIREFOX){
    test('@visual archive HEVC',t=>history(t,'b'));
    if(process.env.RECORD_RTSP && process.env.RECORD_SECOND)
        for(const name of ['camera','other']) test('@visual archive live '+name,t=>history(t,name));
}
