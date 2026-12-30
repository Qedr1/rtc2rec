// View recordings (read) — node --test tests/history_T3.cjs
// FIREFOX with RECORD_RTSP and RECORD_SECOND also checks both HEVC cameras.
const test=require('node:test');
const assert=require('node:assert/strict');
const fs=require('node:fs');
const path=require('node:path');
const {lab,until}=require('./lab_T1.cjs');

async function history(t,name,mode,size){
    const live=['camera','other'].includes(name);
    const {call,files,page,root}=await lab(t,live);
    if(size){
        const source='ffmpeg:virtual?video=testsrc2&size='+size+'#video=h264';
        await call('streams?name='+name+'&src='+encodeURIComponent(source),undefined,200,'PUT');
    }
    const p=await page();
    await p.goto('/');
    const link=p.locator('article[data-id="'+name+'"]').getByRole('link',{name:'records',exact:true});
    const [tab]=await Promise.all([p.waitForEvent('popup',{timeout:6000}),link.click({timeout:5000})]);
    await tab.getByText('No recordings').waitFor({timeout:5000});
    const record='record?src='+name;
    await call(record,{mode:'full'});
    const file=await until(()=>files(name).find(f=>fs.statSync(f).size>50000));
    const parts=path.relative(path.join(root,name),file).split(path.sep);
    const base=parts.pop();
    const stamp=base.slice(0,19);
    const text=stamp.slice(0,10).split('-').reverse().join('.')+' '+stamp.slice(11).replaceAll('-',':');
    const tile=tab.getByRole('button',{name:new RegExp(text)});
    await tile.getByText('Recording').waitFor({timeout:5000});
    assert.equal(new URL(tab.url()).searchParams.get('path'),null);
    assert.deepEqual(await tab.locator('#calendar [role=group]:visible > span').allTextContents(),['Day','Hour']);
    await tab.waitForFunction(()=>document.querySelector('canvas')?.dataset.ready==='true',null,{timeout:15000});
    await tile.locator('.duration').waitFor({state:'visible', timeout:5000});
    assert.match(await tile.locator('.duration').innerText(), /^\d{2}:\d{2}$/);
    const canvas=await tile.locator('canvas').evaluate(c=>[c.width,c.height,
        new Set(c.getContext('2d').getImageData(0,0,c.width,c.height).data).size]);
    assert.equal(canvas[0],256);
    assert.ok(canvas[2]>8);
    await tab.setViewportSize({width:375,height:812});
    assert.ok(await tab.evaluate(()=>document.documentElement.scrollWidth<=innerWidth));
    await tab.setViewportSize({width:1280,height:800});
    const box=await tile.boundingBox();
    assert.equal(box.width,256);
    const displayed=await tile.locator('canvas').boundingBox();
    assert.ok(Math.abs(box.height-canvas[1])<0.001);
    assert.ok(Math.abs(box.height-displayed.height)<0.001 && box.width===displayed.width);
    assert.ok(await tile.evaluate(button=>{
        const stamp=button.querySelector('.stamp').getBoundingClientRect();
        const badge=button.querySelector('.badge').getBoundingClientRect();
        const frame=button.getBoundingClientRect();
        return stamp.bottom<=frame.bottom && stamp.right<=frame.right && badge.top>=frame.top && badge.bottom<stamp.top;
    }));
    if(mode) await tab.evaluate(m=>{const el=document.querySelector('dialog video-stream');el.mode=m;},mode);
    const play=async()=>{
        await tile.click();
        await tab.waitForFunction(()=>{const v=document.querySelector('dialog video');return v?.videoWidth>0&&v.currentTime>0.25;},null,{timeout:18000});
        const protocol=await tab.locator('dialog .mode').innerText();
        if(mode) assert.equal(protocol,mode==='webrtc'?'RTC':mode.toUpperCase());
        const [w,h]=await tab.locator('dialog video').evaluate(v=>[v.videoWidth,v.videoHeight]);
        if(size) assert.equal(w+'x'+h,size);
        assert.equal(canvas[1],Math.round(256*h/w));
        console.log(name,protocol,[w,h],canvas.slice(0,2));
    };
    const download=async active=>{
        const link=tab.getByRole('link',{name:'Загрузить'});
        await link.waitFor({timeout:3000});
        const video=tab.locator('dialog video');
        assert.ok(await video.evaluate(v=>v.controls && !v.controlsList?.contains('nofullscreen')));
        assert.equal(await tab.locator('dialog form, dialog strong').count(),0);
        const close=tab.getByRole('button',{name:'Закрыть',exact:true});
        assert.equal(await close.innerText({timeout:3000}),'');
        for(const width of [375,1280]){
            await tab.setViewportSize({width,height:800});
            assert.ok(await close.evaluate(button=>{
                const dialog=button.closest('dialog');
                const video=dialog.querySelector('video').getBoundingClientRect();
                const mode=dialog.querySelector('.mode').getBoundingClientRect();
                const icon=button.getBoundingClientRect();
                return dialog.getBoundingClientRect().top===video.top && icon.top>=video.top &&
                    icon.top-video.top<=20 && icon.right<=video.right && video.right-icon.right<=20 &&
                    mode.right<=icon.left && icon.bottom<dialog.querySelector('a[download]').getBoundingClientRect().top &&
                    button.contains(document.elementFromPoint(icon.x+icon.width/2,icon.y+icon.height/2));
            }));
            assert.ok(await link.evaluate(a=>{
                const v=document.querySelector('dialog video').getBoundingClientRect();
                const r=a.getBoundingClientRect();
                const alpha=getComputedStyle(a).backgroundColor.split(',')[3];
                return parseFloat(alpha)>0 && parseFloat(alpha)<1 &&
                    r.right<=v.right && r.left>v.left+v.width/2 && r.top>=v.top && r.bottom<=v.bottom-48 &&
                    a.contains(document.elementFromPoint(r.x+r.width/2,r.y+r.height/2));
            }));
        }
        const [save]=await Promise.all([tab.waitForEvent('download',{timeout:8000}),link.click()]);
        assert.equal(save.suggestedFilename(),base);
        const copy=fs.readFileSync(await save.path());
        assert.ok(copy.length>50000);
        const original=fs.readFileSync(file);
        assert.ok(copy.equals(active?original.subarray(0,copy.length):original));
        assert.ok(await tab.locator('dialog').isVisible());
        if(active && await tab.evaluate(()=>document.fullscreenEnabled)){
            await video.evaluate(v=>v.requestFullscreen());
            assert.ok(await video.evaluate(v=>document.fullscreenElement===v));
            await tab.evaluate(()=>document.exitFullscreen());
        }
    };
    await play();
    await download(true);
    const fileSize=fs.statSync(file).size;
    await until(()=>fs.statSync(file).size>fileSize);
    await call(record,{mode:'off'});
    await tab.waitForFunction(()=>document.querySelector('.badge')?.hidden,null,{timeout:7000});
    await until(async()=>!(await call('streams'))[name].consumers?.length);
    const close=async keyboard=>{
        if(keyboard) await tab.keyboard.press('Escape');
        else await tab.getByRole('button',{name:'Закрыть',exact:true}).click();
        await tab.waitForFunction(()=>{
            const e=document.querySelector('dialog video-stream');
            return !e.closest('dialog').open&&!e.ws&&!e.pc&&!e.video.srcObject&&!e.video.hasAttribute('src');
        },null,{timeout:3000});
    };
    await close(false);
    await play();
    await download(false);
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
    await close(true);
    assert.equal(new URL(tab.url()).searchParams.get('path'),null);
    assert.ok(await tile.isVisible());
}

for(const mode of (process.env.FIREFOX ? ['mse'] : ['mse','webrtc','hls'])) test('@visual archive '+mode,t=>history(t,'a',mode));
test('@visual portrait archive',t=>history(t,'a','mse','180x320'));
if(process.env.FIREFOX){
    test('@visual archive HEVC',t=>history(t,'b'));
    if(process.env.RECORD_RTSP && process.env.RECORD_SECOND)
        for(const name of ['camera','other']) test('@visual archive live '+name,t=>history(t,name));
}

const playbackModes=process.env.FIREFOX ? ['mse'] : ['mse','webrtc','hls'];
if(process.env.FIREFOX && process.env.RECORD_RTSP) playbackModes.push('auto');
for(const mode of playbackModes) {
    test('@visual archive timeline and repeated seeks '+mode,async t=>{
        const live=mode==='auto';
        const name=live?'camera':'a';
        const {call,files,root,page}=await lab(t,live);
        const record='record?src='+name;
        const p=await page();
        await call(record,{mode:'full'});
        const file=await until(()=>files(name).find(f=>fs.statSync(f).size>50000));
        const folder=path.dirname(path.relative(path.join(root,name),file));
        await p.goto('/archive.html?src='+name+'&path='+folder);
        if(!live) await p.evaluate(m=>document.querySelector('dialog video-stream').mode=m,mode);
        const tile=p.locator('#entries button').first();
        const video=p.locator('dialog video');
        const time=p.locator('dialog #time');
        const slider=p.locator('dialog input[type=range]');
        const open=async()=>{
            await tile.click();
            await p.waitForFunction(()=>document.querySelector('dialog video')?.currentTime>0.2,null,{timeout:15000});
            assert.equal(await p.locator('dialog .mode').innerText(),live?'MSE':mode==='webrtc'?'RTC':mode.toUpperCase());
            await time.waitFor({timeout:4000});
            assert.match(await time.innerText(),/^\d\d:\d\d \/ \d\d:\d\d$/);
        };
        const position=()=>mode==='webrtc'?slider.evaluate(el=>el.valueAsNumber):video.evaluate(v=>v.currentTime);
        const seek=async seconds=>{
            if(await slider.isVisible()){
                await slider.evaluate((s,t)=>{
                    s.value=t;
                    s.dispatchEvent(new Event('input'));
                    s.dispatchEvent(new Event('change'));
                },seconds);
            } else await video.evaluate((v,t)=>v.currentTime=t,seconds);
            await until(async()=>Math.abs(await position()-seconds)<0.6 &&
                await video.evaluate(v=>!v.seeking&&v.readyState>=2),8000);
        };
        await open();
        const duration=async()=>Number((await time.innerText()).split(':').at(-1));
        const first=await duration();
        if(mode==='hls'){
            // Seek while a growing playlist is replacing the previous snapshot.
            await video.evaluate(v=>v.addEventListener('emptied',()=>{
                const slider=document.querySelector('dialog input[type=range]');
                slider.value=1;
                slider.dispatchEvent(new Event('change'));
                v.addEventListener('playing',()=>v.dataset.resumed='yes',{once:true});
            },{once:true}));
            await until(()=>video.evaluate(v=>v.dataset.resumed==='yes'),8000);
        }
        await until(async()=>await duration()>=Math.max(8,first+2),18000);
        await seek(1);
        await until(async()=>await position()>1.6);
        await call(record,{mode:'off'});
        await p.locator('.badge').waitFor({state:'hidden',timeout:6000});
        await p.keyboard.press('Escape');
        await p.locator('dialog').waitFor({state:'hidden'});
        await p.setViewportSize({width:375,height:812});
        await open();
        const total=Number(require('node:child_process').execFileSync('ffprobe',['-v','error',
            '-show_entries','format=duration','-of','csv=p=0',file],{timeout:10000}));
        await until(async()=>Math.abs(await duration()-total)<1);
        if(mode==='mse'||live) assert.ok(await video.evaluate(v=>v.buffered.end(0)<v.duration-2));
        await video.evaluate(v=>v.pause());
        await seek(total-1.6);
        assert.ok(await video.evaluate(v=>v.paused));
        await video.evaluate(v=>{v.play()});
        await until(()=>video.evaluate(v=>!v.paused&&v.readyState>=2),5000);
        await until(async()=>await position()>total-1.1);
        await seek(0);
        await until(async()=>await position()>0.6&&await position()<2);
        await seek(total/2);
        await until(async()=>await position()>total/2+0.5);
        assert.ok(await video.evaluate(v=>v.controls&&!v.error&&v.videoWidth>0));
        // Verify a decoded frame after the seek, independently of the timeline label.
        const frame=await video.evaluate(v=>new Promise((resolve,reject)=>{
            const timeout=setTimeout(()=>reject(Error('No frame after seek')),5000);
            v.requestVideoFrameCallback((_,info)=>{
                clearTimeout(timeout);
                resolve({media:info.mediaTime,current:v.currentTime,audio:v.mozHasAudio});
            });
        }));
        if(mode!=='webrtc'){
            assert.ok(Math.abs(frame.media-frame.current)<0.35,JSON.stringify(frame));
            assert.ok(frame.media>=total/2-0.1&&frame.media<total/2+2,JSON.stringify(frame));
        }
        if(live) {
            assert.equal(frame.audio,true);
            console.log('HEVC with audio after seek',frame);
        }
        if(await p.evaluate(()=>document.fullscreenEnabled)){
            await video.evaluate(v=>v.requestFullscreen());
            assert.ok(await video.evaluate(v=>document.fullscreenElement===v));
            await p.evaluate(()=>document.exitFullscreen());
        }
        await seek(total-0.5);
        await until(async()=>mode==='webrtc'?await p.locator('dialog .status').innerText()==='Ended':
            await video.evaluate(v=>v.ended),8000);
        await seek(0);
        await video.evaluate(v=>{v.play()});
        await until(()=>video.evaluate(v=>!v.paused&&v.readyState>=2),5000);
        await until(async()=>await position()>0.5&&await position()<2);
        await p.keyboard.press('Escape');
    });
}

test('@visual archive calendar follows available periods and browser history',async t=>{
    const {call,files,page,root}=await lab(t,false,false,{basePath:'/cams'});
    await call('record?src=a',{mode:'full'});
    const sample=await until(()=>files('a').find(f=>fs.statSync(f).size>50000));
    await call('record?src=a',{mode:'off'});
    const add=(stamp,minute='00')=>{
        const dir=path.join(root,'b',stamp);
        fs.mkdirSync(dir,{recursive:true});
        fs.copyFileSync(sample,path.join(dir,stamp.replaceAll('/','-').replace(/-(..)$/,'_$1')+'-'+minute+'-00.mp4'));
    };
    add('2024/03/02/05');
    add('2025/06/09/07');
    for(let d=1;d<=31;d++) add('2025/12/'+String(d).padStart(2,'0')+'/02');
    for(let h=0;h<24;h++) add('2025/12/31/'+String(h).padStart(2,'0'));
    fs.mkdirSync(path.join(root,'b/2026/01/01/01'),{recursive:true});
    const p=await page();
    p.setDefaultTimeout(6000);
    const errors=[];
    p.on('pageerror',e=>errors.push(e.message));
    const route='/cams/archive.html?src=b';
    const group=name=>p.getByRole('group',{name,exact:true});
    const link=(level,text)=>group(level).getByRole('link',{name:text,exact:true});
    const selected=async (stamp, waitForPath=true)=>{
        if (waitForPath) await p.waitForURL(u=>u.searchParams.get('path')===stamp);
        const [year,month,day,hour]=stamp.split('/');
        await p.getByText(day+'.'+month+'.'+year+' '+hour+':00:00',{exact:true}).waitFor();
        assert.deepEqual(await p.locator('#calendar [aria-current]').evaluateAll(list=>list.map(a=>a.dataset.value)),stamp.split('/'));
    };
    await p.goto(route);
    await selected('2025/12/31/23',false);
    assert.equal(new URL(p.url()).search,'?src=b');
    assert.equal(await p.locator('#period span').innerText(),'31 December 2025');
    assert.equal(await p.locator('#period strong').innerText(),'23:00');
    assert.deepEqual(await group('Year').getByRole('link').allTextContents(),['2024','2025']);
    assert.deepEqual(await group('Month').getByRole('link').allTextContents(),['Jun','Dec']);
    assert.equal(await group('Day').getByRole('link').count(),31);
    assert.equal(await group('Hour').getByRole('link').count(),24);
    for(const width of [1280,768,390,320]){
        await p.setViewportSize({width,height:800});
        await p.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
        assert.ok(await p.evaluate(()=>{
            const rows=document.querySelectorAll('.periods');
            return document.documentElement.scrollWidth<=innerWidth && [...rows].every(row=>{
                const active=row.querySelector('[aria-current]').getBoundingClientRect();
                const box=row.getBoundingClientRect();
                const label=row.previousElementSibling.getBoundingClientRect();
                return active.left>=box.left-1 && active.right<=box.right+1 && label.right<=box.left &&
                    (innerWidth<1120 || row.scrollWidth<=row.clientWidth);
            });
        }),width+'px');
    }
    await p.evaluate(()=>window.sameDocument=true);
    await link('Hour','08').press('Enter');
    await selected('2025/12/31/08');
    await link('Day','12').click();
    await selected('2025/12/12/02');
    assert.deepEqual(await group('Hour').getByRole('link').allTextContents(),['02']);
    await link('Month','Jun').click();
    await selected('2025/06/09/07');
    await link('Year','2024').click();
    await selected('2024/03/02/05');
    assert.equal(await group('Month').count(),0);
    assert.equal(await p.locator('#period span').innerText(),'02 March 2024');
    await p.goBack();
    await selected('2025/06/09/07');
    await p.goForward();
    await selected('2024/03/02/05');
    assert.ok(await p.evaluate(()=>window.sameDocument));
    add('2024/03/02/05','15');
    await p.getByText('02.03.2024 05:15:00').waitFor();
    await p.goto(route+'&path=2025/12');
    await selected('2025/12/31/23');
    await p.goto(route+'&path=2025/06/09/07');
    await selected('2025/06/09/07');
    // A slow response for the first click must not overwrite the next selection.
    const slow=u=>u.searchParams.get('format')==='calendar' && u.searchParams.get('path')==='2024';
    let held;
    await p.route(slow,route=>{held=route},{times:1});
    await link('Year','2024').click();
    await until(()=>held);
    await link('Month','Dec').click();
    await selected('2025/12/31/23');
    await held.continue();
    await p.locator('#entries canvas[data-ready=true]').waitFor();
    await selected('2025/12/31/23');
    await p.goto(route+'&path=2026/01/01/01');
    await p.getByText('No recordings').waitFor();
    assert.equal(await p.locator('#entries button').count(),0);
    await p.getByRole('link',{name:'Latest recordings'}).click();
    await selected('2025/12/31/23');
    await p.route(u=>u.searchParams.get('format')==='calendar',r=>r.fulfill({status:503}),{times:1});
    await p.reload();
    await p.getByText('Archive unavailable').waitFor();
    await selected('2025/12/31/23');
    assert.deepEqual(errors,[]);
});
