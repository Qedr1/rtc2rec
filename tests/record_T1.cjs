// node --test tests/record_T1.cjs
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const {lab,until,inspect} = require('./lab_T1.cjs');

test('record: derive the ONVIF port independently of RTSP and preserve overrides', async t=>{
    const {call,stop,start,config}=await lab(t);
    const put=src=>call('streams?name=cam&src='+encodeURIComponent(src),undefined,200,'PUT');
    const camera=body=>call('record?src=cam',body);
    await put('rtsps://operator:secret@[::1]:8554/live?profile=1');
    assert.equal((await camera()).onvif,'onvif://[::1]:8899');
    await camera({mode:'off'});
    assert.ok(!fs.readFileSync(config,'utf8').includes('8899'));
    await put('rtsp://localhost:554/video');
    assert.equal((await camera()).onvif,'onvif://localhost:8899');
    assert.equal((await camera({onvif:'onvif://device/custom'})).onvif,'onvif://device:8899/custom');
    const explicit='onvif://device:8080/custom';
    await camera({onvif:explicit});
    await stop(); await start();
    assert.equal((await camera()).onvif,explicit);
    assert.equal((await camera({onvif:''})).onvif,'onvif://localhost:8899');
    await put('onvif://operator:secret@localhost:2020?subtype=main');
    assert.equal((await camera()).onvif,'onvif://localhost:2020');
    assert.equal((await call('record?src=b')).onvif,'');
});

test('record/config: validate, persist, inherit, reset and restart', async t=>{
    const {call,root,stop,start,config}=await lab(t);
    const globals = await call('record/config');
    assert.deepEqual(globals,{root,segment:'10m',prebuffer:'10s',postbuffer:'10s',retention:'24*7'});
    const before = fs.readFileSync(config,'utf8');
    await call('record/config',{...globals,root:'../escape'},400);
    await call('record/config',{...globals,segment:'-1m'},400);
    await call('record?src=a',{mode:'both'},400);
    await call('record?src=missing',{mode:'full'},404);
    assert.equal(fs.readFileSync(config,'utf8'),before);
    await call('record/config',{...globals,prebuffer:'7s'});
    await call('record?src=a',{prebuffer:'2s'});
    await stop(); await start();
    assert.equal((await call('record?src=a')).effective.prebuffer,'2s');
    assert.equal((await call('record?src=b')).effective.prebuffer,'7s');
    await call('record?src=a',{prebuffer:''});
    assert.equal((await call('record?src=a')).effective.prebuffer,'7s');
    assert.match(fs.readFileSync(config,'utf8'),/virtual\?video=testsrc2/);
});

test('record/full: independent decodable AVC and HEVC segments without viewers',async t=>{
    const {call,files,root}=await lab(t);
    for (const name of ['a','b']) await call('record?src='+name,{mode:'full',segment:'2s'});
    await until(()=>files('a').length>=3 && files('b').length>=3,30000);
    for (const name of ['a','b']) {
        await call('record?src='+name,{mode:'off'});
        assert.equal((await call('record?src='+name)).state,'off');
        for (const file of files(name).slice(0,2)) {
            const stamp=require('node:path').basename(file);
            assert.equal(file,require('node:path').join(root,name,...stamp.slice(0,13).split(/[-_]/),stamp));
            const video=inspect(file,name==='a'?'h264':'hevc',false);
            assert.equal(video.width,320);
            assert.equal(video.height,180);
            assert.ok(+video.duration>=1.8 && +video.duration<4.2);
        }
    }
});

test('record/motion: no fallback to full on lost events, media probe still works',async t=>{
    const {call,files,root}=await lab(t);
    await call('record?src=a',{mode:'motion'});
    await until(async()=> (await call('record?src=a')).onvif_state==='error');
    const probe=await call('streams?src=a&video=all&audio=all&onvif');
    assert.ok(probe.producers.length);
    assert.ok(probe.onvif.error);
    assert.equal(files('a').length,0);
    assert.ok(!fs.existsSync(root+'/a'));
    await call('record?src=a',{mode:'off'});
});

test('record: disk error, recovery and stream removal',async t=>{
    const {call,root,files}=await lab(t);
    fs.writeFileSync(root+'/a','keep');
    await call('record?src=a',{mode:'full'});
    await until(async()=> (await call('record?src=a')).error);
    assert.equal(fs.readFileSync(root+'/a','utf8'),'keep');
    fs.unlinkSync(root+'/a');
    await until(()=>files('a').length>0,25000);
    await call('streams?src=a',undefined,200,'DELETE');
    await call('record?src=a',undefined,404);
    assert.ok(!(await call('record')).a);
});

test('live ONVIF and RTSP: receive motion, include video history and audio, close on timeout',
    {skip:!process.env.RECORD_RTSP || !process.env.RECORD_ONVIF},async t=>{
        const {call,files}=await lab(t,true);
        const probe=await call('streams?src=camera&video=all&audio=all&onvif');
        assert.equal(probe.onvif.subscribed,true);
        assert.ok(probe.onvif.topics.some(s=>s.includes('Motion')));
        const api='record?src=camera';
        await call(api,{mode:'motion'});
        await until(async()=> (await call(api)).onvif_state==='connected');
        await until(async()=> (await call(api)).buffer_seconds>=10,30000);
        console.log('Ready for motion');
        await until(async()=> (await call(api)).state==='recording',120000);
        await until(async()=> (await call(api)).state==='waiting',120000);
        const status=await call(api);
        assert.ok(Date.now()-Date.parse(status.last_motion)>=9990);
        const file=files('camera').at(-1);
        assert.ok(+inspect(file,'hevc',true).duration>=19.5);
    });

test('record: RTSP outage, reconnect and replace the recorded stream',async t=>{
    const source=await lab(t,false,true);
    const {call,files}=await lab(t);
    const replace=name=>call('streams?name=relay&src='+encodeURIComponent('rtsp://'+source.rtsp+'/'+name),undefined,200,'PUT');
    await replace('a');
    await call('record?src=relay',{mode:'full'});
    await call('record?src=b',{mode:'full'});
    const growing=async n=>files('relay').length>=n && fs.statSync(files('relay').at(-1)).size>50000;
    await until(()=>growing(1));
    await source.stop();
    await until(async()=> (await call('record?src=relay')).error);
    const b=files('b')[0];
    const bytes=fs.statSync(b).size;
    await source.start();
    await until(()=>growing(2),30000);
    assert.ok(fs.statSync(b).size>bytes);
    await replace('b');
    await until(()=>growing(3));
    await call('record?src=relay',{mode:'off'});
    await call('record?src=b',{mode:'off'});
    const clips=files('relay');
    assert.equal(clips.length,3);
    for(const [i,file] of clips.entries()) inspect(file,i===2?'hevc':'h264',false);
});

test('record: preserve existing files and refuse a redirected camera directory',async t=>{
    const {call,root,files}=await lab(t);
    const path=require('node:path');
    fs.mkdirSync(root+'/archive');
    fs.symlinkSync(root+'/archive',root+'/a');
    await call('record?src=a',{mode:'full'});
    await until(async()=> (await call('record?src=a')).error);
    assert.deepEqual(fs.readdirSync(root+'/archive'),[]);
    fs.unlinkSync(root+'/a');
    fs.mkdirSync(root+'/a');
    const reserved=[];
    for (let i=-1;i<=30;i++) {
        const d=new Date(Date.now()+i*1000);
        const stamp=new Date(+d-d.getTimezoneOffset()*60000).toISOString().slice(0,19).replace('T','_').replaceAll(':','-');
        const hour=path.join(root,'a',...stamp.slice(0,13).split(/[-_]/));
        fs.mkdirSync(hour,{recursive:true});
        const file=path.join(hour,stamp+'.mp4');
        fs.writeFileSync(file,'keep');
        reserved.push(file);
    }
    await until(()=>files('a').length>reserved.length,25000);
    await call('record?src=a',{mode:'off'});
    for(const file of reserved) assert.equal(fs.readFileSync(file,'utf8'),'keep');
    assert.match(files('a').find(file=>!reserved.includes(file)),/_01\.mp4$/);
});

test('record: credentials stay private and survive changing the mode',async t=>{
    const {call,config,stop,start}=await lab(t);
    const secret=require('node:crypto').randomUUID();
    await call('record?src=a',{username:'operator',password:secret});
    await call('record?src=a',{mode:'motion'});
    await until(async()=> (await call('record?src=a')).onvif_state==='error');
    assert.ok(!JSON.stringify(await call('record')).includes(secret));
    assert.ok(fs.readFileSync(config,'utf8').includes(secret));
    await stop();await start();
    assert.ok(!JSON.stringify(await call('record?src=a')).includes(secret));
    await call('record?src=a',{mode:'off',username:'',password:''});
    assert.ok(!fs.readFileSync(config,'utf8').includes(secret));
});

test('record/config: validate retention, persist its expression and keep recording',async t=>{
    const {call,config,start,stop,files}=await lab(t);
    const settings=await call('record/config');
    assert.equal(settings.retention,'24*7');
    const before=fs.readFileSync(config,'utf8');
    for(const retention of [null,false,{},'','-1','1/0','(24*7','1+','2**4','a','24h','0.00000000000001','99999999999999','24/*7*/']) {
        await call('record/config',{retention},400);
        assert.equal(fs.readFileSync(config,'utf8'),before);
    }
    for(const [expr,hours] of [['168',168],['24*30',720],['(1+2)*24 - 12/2',66],['3/2',1.5],['0',0]]){
        assert.equal((await call('record/config?retention='+encodeURIComponent(expr))).hours,hours);
    }
    assert.equal((await call('record/config')).retention,'24*7');
    await call('record?src=a',{mode:'full'});
    const file=await until(()=>files('a').find(f=>fs.statSync(f).size>50000));
    const retention='24 * (3+4)';
    await call('record/config',{retention:168});
    assert.equal((await call('record/config')).retention,'168');
    await call('record/config',{retention:'0'});
    assert.equal((await call('record/config')).retention,'0');
    await call('record/config',{retention});
    const bytes=fs.statSync(file).size;
    await until(()=>fs.statSync(file).size>bytes);
    assert.deepEqual(files('a'),[file]);
    await call('record?src=a',{mode:'off'});
    await stop();
    assert.ok(fs.readFileSync(config,'utf8').includes(retention));
    await start();
    assert.equal((await call('record/config')).retention,retention);
});
