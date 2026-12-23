// Browse and playback (read) — node --test tests/records_T3.cjs
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const {lab,until}=require('./lab_T1.cjs');

test('only camera/calendar/recording paths can be listed or opened', async t=>{
    const {call,root,url,config,start,stop}=await lab(t);
    const list='records?src=a';
    const calendar=list+'&format=calendar';
    const empty={path:'',levels:[null,null,null,null]};
    assert.deepEqual(await call(list),[]);
    assert.deepEqual(await call(calendar),empty);
    assert.ok(!fs.existsSync(root+'/a'));
    const hour='2024/02/29/23', name='2024-02-29_23-00-00.mp4';
    const dir=path.join(root,'a',hour);
    fs.mkdirSync(dir,{recursive:true});
    fs.writeFileSync(path.join(root,'a',name),'old');
    fs.symlinkSync(root,path.join(root,'a','2023'));
    fs.symlinkSync(path.join(root,'camera.yaml'),path.join(dir,name));
    fs.writeFileSync(path.join(dir,'2024-02-29_22-00-00.mp4'),'wrong hour');
    assert.deepEqual(await call(list),[{name:'2024'}]);
    assert.deepEqual(await call(list+'&path='+hour),[]);
    assert.deepEqual(await call(calendar),empty);
    for (const suffix of ['&format=calendar','&path=2024/02/30','&path='+hour+'/'+name,'&end=10']) {
        await call(calendar+suffix,undefined,400);
    }
    for (const query of ['src=missing','src=..','src=a&src=b','src=a&path=2023',
        ...['..','/etc','2024/02/30','2024/02/29/24','2024%2f..','%252e%252e',
            '2024%5c..',hour+'/'+name,hour+'/x.mp4',hour+'/2024-02-29_22-00-00.mp4',
            hour+'/../'+name,name].map(x=>'src=a&path='+x)]) {
        const r=await fetch(url+'/api/records?'+query,{signal:AbortSignal.timeout(5000)});
        assert.ok([400,403,404].includes(r.status),query+' '+r.status);
        assert.ok(!(await r.text()).includes(root));
    }
    await call(list,{},405);
    await call(list+'&format=download',undefined,400);
    await call(list+'&path='+hour+'/../'+name+'&format=download',undefined,400);
    await call(list+'&path='+hour+'/'+name+'&format=download',undefined,404);
    fs.unlinkSync(path.join(dir,name));
    if(process.platform!=='win32'){
        fs.linkSync(path.join(root,'camera.yaml'),path.join(dir,name));
        await call(list+'&path='+hour+'/'+name,undefined,404);
        await call(list+'&path='+hour+'/'+name+'&format=download',undefined,404);
        assert.deepEqual(await call(list+'&path='+hour),[]);
        assert.deepEqual(await call(calendar),empty);
        fs.unlinkSync(path.join(dir,name));
        require('node:child_process').execFileSync('mkfifo',[path.join(dir,name)]);
        await call(list+'&path='+hour+'/'+name,undefined,404);
    }
    const settings=await call('record/config');
    await call('record/config',{...settings,root:root+'/a/2023'});
    await call(list,undefined,404);
    await call('record/config',{...settings,root:root+'/missing'});
    assert.deepEqual(await call(list),[]);
    assert.ok(!fs.existsSync(root+'/missing'));
    await stop();
    fs.writeFileSync(config,fs.readFileSync(config,'utf8').replace(/^ +root:.*$/m,''));
    await start();
    await call(list,undefined,403);
});

test('recorded MP4 and HLS ranges refer to this clip, including while recording',async t=>{
    const {call,files,root,url}=await lab(t);
    await call('record?src=a',{mode:'full'});
    const file=await until(()=>files('a').find(f=>fs.statSync(f).size>50000));
    const key=path.relative(root+'/a',file);
    const endpoint='records?src=a&path=';
    const calendar='records?src=a&format=calendar';
    assert.deepEqual(await call(calendar),{path:path.dirname(key),levels:path.dirname(key).split('/').map(x=>[x])});
    const list=()=>call(endpoint+path.dirname(key));
    assert.deepEqual(await list(),[{name:path.basename(file),recording:true}]);
    const src=url+'/api/'+endpoint+key;
    const get=async (suffix='',headers={})=>{
        const r=await fetch(src+suffix,{headers,signal:AbortSignal.timeout(10000)});
        assert.ok(r.ok,r.statusText);
        return r;
    };
    const current=await until(async()=>{
        const body=await (await get('&format=hls')).text();
        return body.includes('#EXTINF:')&&body;
    });
    assert.doesNotMatch(current,/#EXT-X-ENDLIST/);
    const snapshot=await get('&format=download');
    assert.equal(snapshot.headers.get('content-disposition'),'attachment; filename="'+path.basename(file)+'"');
    const prefix=Buffer.from(await snapshot.arrayBuffer());
    assert.equal(+snapshot.headers.get('content-length'),prefix.length);
    let pos=0, last;
    while(pos<prefix.length){
        const n=prefix.readUInt32BE(pos);
        assert.ok(n>=8);
        last=prefix.toString('ascii',pos+4,pos+8);
        pos+=n;
    }
    assert.equal(pos,prefix.length);
    assert.equal(last,'mdat');
    const size=fs.statSync(file).size;
    await until(()=>fs.statSync(file).size>size);
    await call('record?src=a',{mode:'off'});
    await until(async()=>!(await list())[0].recording);
    const data=fs.readFileSync(file);
    assert.ok(prefix.length<data.length && prefix.equals(data.subarray(0,prefix.length)));
    assert.ok(Buffer.from(await (await get('&format=download')).arrayBuffer()).equals(data));
    const partial=await get('&format=download',{Range:'bytes=0-63'});
    assert.equal(partial.status,206);
    assert.ok(Buffer.from(await partial.arrayBuffer()).equals(data.subarray(0,64)));
    const r=await get('',{Range:'bytes=0-63'});
    assert.equal(r.status,206);
    assert.deepEqual(Buffer.from(await r.arrayBuffer()),data.subarray(0,64));
    const playlist=await (await get('&format=hls')).text();
    assert.match(playlist,/#EXT-X-ENDLIST/);
    assert.ok(playlist.includes(current.slice(current.indexOf('#EXT-X-MAP'))),'published ranges must not move');
    const ranges=[...playlist.matchAll(/BYTERANGE[:="]+(\d+)@(\d+)/g)];
    assert.ok(ranges.length>=2);
    let offset=0;
    for(const [,size,start] of ranges){
        assert.equal(+start,offset);
        offset+=+size;
    }
    assert.equal(offset,data.length);
    // Each published segment URL must keep its original size even after the file grows.
    const segments=[...playlist.matchAll(/#EXT-X-BYTERANGE:(\d+)@(\d+)\n([^\n]+)/g)];
    assert.equal(segments.length,ranges.length-1);
    for(const [,size,from,uri] of segments){
        const end=Number(from)+Number(size);
        const part=await fetch(new URL(uri,src),{headers:{Range:'bytes='+from+'-'},signal:AbortSignal.timeout(5000)});
        assert.equal(part.status,206);
        assert.equal(part.headers.get('content-range'),'bytes '+from+'-'+(end-1)+'/'+end);
        assert.ok(Buffer.from(await part.arrayBuffer()).equals(data.subarray(Number(from),end)));
    }
    for (const suffix of ['&end=0','&end=bad','&end=-2','&end=1&end=2','&end=4&format=download']) {
        await call('records?src=a&path='+key+suffix,undefined,400);
    }
    await call('records?src=a&path='+key+'&end='+(data.length+1),undefined,416);
    assert.ok(Buffer.from(await (await get()).arrayBuffer()).equals(data));
    const copies=['_100','_99','_01'].map(s=>path.basename(file,'.mp4')+s+'.mp4');
    for (const name of copies) fs.copyFileSync(file,path.join(path.dirname(file),name));
    assert.deepEqual((await list()).map(item=>item.name),[...copies,path.basename(file)]);
});

if (process.env.RECORD_RTSP) test('MSE sends only the requested tracks from an HEVC recording with sound',async t=>{
    const {call,files,root,url}=await lab(t,true);
    await call('record?src=camera',{mode:'full'});
    const file=await until(()=>files('camera').find(f=>fs.statSync(f).size>50000 && fs.readFileSync(f).includes('fLaC')));
    await until(()=>fs.readFileSync(file).lastIndexOf('tfhd')>50000);
    await call('record?src=camera',{mode:'off'});
    const key=path.relative(path.join(root,'camera'),file);
    const src=url.replace('http:','ws:')+'/api/records?src=camera&path='+key;
    for(const audio of [false,true]){
        const codecs='hvc1.1.6.L153.B0'+(audio?',flac':'');
        const socket=new WebSocket(src);
        socket.binaryType='arraybuffer';
        socket.onopen=()=>socket.send(JSON.stringify({type:'mse',value:codecs}));
        const tracks=new Set();
        let init=false;
        try {
            for await(const [event] of require('node:events').on(socket,'message',{signal:AbortSignal.timeout(10000)})){
                if(typeof event.data==='string'){
                    const msg=JSON.parse(event.data);
                    if(msg.type==='ended') break;
                    assert.deepEqual(msg,{type:'mse',value:'video/mp4; codecs="'+codecs+'"'});
                }else{
                    const box=Buffer.from(event.data);
                    if(!init){
                        assert.ok(box.includes('vide'));
                        assert.equal(box.includes('soun'),audio);
                        init=true;
                    }else{
                        const offset=box.indexOf('tfhd');
                        assert.ok(offset>0);
                        tracks.add(box.readUInt32BE(offset+8));
                    }
                }
            }
        } finally { socket.close(); }
        assert.deepEqual(tracks,new Set(audio?[1,2]:[1]));
    }
});

test('archive timeline tracks complete fragments and seeks to the preceding video keyframe', async t=>{
    const {call,files,root,url}=await lab(t);
    await call('record?src=a',{mode:'full'});
    const file=await until(()=>files('a').find(f=>fs.statSync(f).size>50000));
    const key=path.relative(root+'/a',file);
    const socket=new WebSocket(url.replace('http:','ws:')+'/api/records?src=a&path='+key);
    t.after(()=>socket.close());
    socket.binaryType='arraybuffer';
    const messages=[];
    const send=(type,value)=>socket.send(JSON.stringify({type,value}));
    socket.onmessage=({data})=>messages.push(typeof data==='string'?JSON.parse(data):Buffer.from(data));
    await require('node:events').once(socket,'open',{signal:AbortSignal.timeout(5000)});
    send('timeline');
    const first=await until(()=>messages.find(m=>m.type==='timeline'&&m.value.growing),6000);
    await until(()=>messages.some(m=>m.type==='timeline'&&m.value.duration>Math.max(5,first.value.duration+1)));
    await call('record?src=a',{mode:'off'});
    const last=await until(()=>messages.find(m=>m.type==='timeline'&&!m.value.growing));
    const probe=JSON.parse(require('node:child_process').execFileSync('ffprobe',['-v','error',
        '-select_streams','v','-show_entries','packet=pts_time,flags,pos:stream=duration','-of','json',file],
        {timeout:10000}));
    assert.ok(Math.abs(last.value.duration-Number(probe.streams[0].duration))<0.05);
    send('mse','avc1.640029');
    await until(()=>messages.some(m=>m.type==='mse'));
    for (const time of [-1,'bad',last.value.duration+1]){
        const count=messages.filter(m=>m.type==='error').length;
        send('seek',{mode:'mse',id:1,time});
        await until(()=>messages.filter(m=>m.type==='error').length>count);
    }
    const original=fs.readFileSync(file);
    let id=0;
    for (const time of [4.5,0,2.4,last.value.duration]){
        send('seek',{mode:'mse',id:++id,time});
        const ack=await until(()=>messages.find(m=>m.type==='seek'&&m.value.id===id));
        const frame=await until(()=>messages.slice(messages.indexOf(ack)+1).find(Buffer.isBuffer));
        const packet=probe.packets.findLast(p=>p.flags.includes('K')&&+p.pts_time<=time);
        const offset=frame.indexOf('mdat')+4;
        assert.ok(offset>4);
        assert.ok(frame.subarray(offset).equals(original.subarray(+packet.pos,+packet.pos+frame.length-offset)));
    }
});
