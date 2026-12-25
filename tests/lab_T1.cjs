// Run with GO2RTC_BIN pointing to a fresh build. Only loopback listeners and private archives.
const {spawn,execFileSync} = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');
const assert = require('node:assert/strict');
const {setTimeout: delay} = require('node:timers/promises');
const {once} = require('node:events');

async function until(check, timeout = 15000) {
    const end = Date.now() + timeout;
    do {
        const value = await check();
        if (value) return value;
        await delay(80);
    } while (Date.now() < end);
    throw Error('Timed out waiting for ' + check);
}

async function freeAddress(){
    const listener = require('node:net').createServer().listen(0, '127.0.0.1');
    await once(listener, 'listening');
    const address = '127.0.0.1:' + listener.address().port;
    listener.close();
    return address;
}

async function lab(t, live = false, relay = false, options = {}) {
    const root = fs.mkdtempSync(path.join(require('node:os').tmpdir(), 'record-'));
    const config = path.join(root, 'camera.yaml');
    const address = await freeAddress();
    const rtsp = relay ? await freeAddress() : '';
    const url = 'http://' + address;
    const basePath = options.basePath || '';
    const password = require('node:crypto').randomBytes(16).toString('hex');
    const headers = options.username ? {Authorization:'Basic '+Buffer.from(options.username+':'+password).toString('base64')} : {};
    const socket = options.unix ? path.join(root,'api.sock') : undefined;
    let proc;
    const stop = async () => {
        if (proc && proc.exitCode === null && !proc.signalCode) {
            const done = once(proc,'exit', {signal: AbortSignal.timeout(12000)});
            proc.kill();
            const [code] = await done;
            assert.equal(code,0);
        }
    };
    t.after(async () => { await stop(); fs.rmSync(root,{recursive:true,force:true}); });
    fs.writeFileSync(config, [
        'api:', '  listen: '+address, '  base_path: '+JSON.stringify(basePath),
        ...(options.username ? ['  username: '+options.username, '  password: "'+password+'"', '  local_auth: '+!!options.localAuth] : []),
        ...(options.logLevel ? ['log:', '  level: '+options.logLevel] : []),
        ...(socket ? ['  unix_listen: '+socket] : []),
        'rtsp:', '  listen: '+JSON.stringify(rtsp), 'webrtc:', '  listen: ""',
        ...(options.localTracker ? ['webtorrent:', '  trackers: ["ws://'+address+basePath+'/api/webtorrent"]'] : []),
        ...(options.homekit ? ['homekit:', '  a: {}'] : []),
        'streams:', '  a: ffmpeg:virtual?video=testsrc2&size=320x180#video=h264',
        ...(options.localTracker ? ['  tone: exec:ffmpeg -re -f lavfi -i sine -c:a libopus -rtsp_transport tcp -f rtsp {output}'] : []),
        '  b: ffmpeg:virtual?video=testsrc2&size=320x180#video=h265',
        ...(live ? ['  camera: ${RECORD_RTSP}'] : []),
        ...(live && process.env.RECORD_SECOND ? ['  other: ${RECORD_SECOND}'] : []),
        'record:', '  root: '+root, '  streams:', '    a:', '      onvif: onvif://127.0.0.1:1',
        ...(live ? ['    camera:', '      onvif: ${RECORD_ONVIF}'] : []),
        ...(live && process.env.RECORD_SECOND_ONVIF ? ['    other:', '      onvif: ${RECORD_SECOND_ONVIF}'] : []), ''
    ].join('\n'),{mode:0o600});
    const call = async (endpoint, body, status = 200, method = body ? 'PUT' : 'GET') => {
        const response = await fetch(url+basePath+'/api/'+endpoint, {
            // The lab restarts the server on the same port. Isolate requests across processes.
            method, headers:{...headers,Connection:'close'}, body: JSON.stringify(body), signal: AbortSignal.timeout(18000)
        });
        const text = await response.text();
        assert.equal(response.status,status,endpoint + ' returned ' + response.status);
        if (status===200 && text) return JSON.parse(text);
    };
    const start = async () => {
        proc = spawn(path.resolve(process.env.GO2RTC_BIN || './go2rtc'),['-c',config],
            {cwd:root,stdio:'ignore'});
        await until(async () => {
            assert.equal(proc.exitCode,null);
            return call('streams').catch(()=>false);
        });
    };
    await start();
    const page = async (authorized = true) => {
        const {chromium,firefox} = require('@playwright/test');
        const browser = process.env.FIREFOX ? await firefox.launch({executablePath:process.env.FIREFOX}) :
            await chromium.launch({executablePath:process.env.CHROMIUM || '/usr/bin/chromium',args:['--no-sandbox']});
        t.after(()=>browser.close());
        const context = await browser.newContext({
            baseURL:url,
            proxy:options.proxy,
            extraHTTPHeaders:authorized && !options.username ? headers : {},
            httpCredentials:authorized && options.username ? {username:options.username, password} : undefined,
        });
        return context.newPage();
    };
    const files = (name,dir=root) => fs.existsSync(path.join(dir,name)) ?
        fs.readdirSync(path.join(dir,name),{recursive:true}).filter(n=>n.endsWith('.mp4')).sort().map(n=>path.join(dir,name,n)) : [];
    return {root,url,config,headers,socket,call,start,stop,page,files,rtsp};
}

function inspect(file,codec,sound) {
    assert.match(path.basename(file),/^\d{4}-\d\d-\d\d_\d\d-\d\d-\d\d\.mp4$/);
    const out = JSON.parse(execFileSync('ffprobe',['-v','error','-show_streams','-show_packets',
        '-show_entries','packet=stream_index,pts_time,flags:stream=codec_name,codec_type,width,height,duration',
        '-of','json',file],{timeout:20000,maxBuffer:16000000}));
    const video = out.streams.find(s=>s.codec_type==='video');
    assert.equal(video.codec_name,codec);
    const av = out.streams.map((_,i)=>out.packets.filter(p=>p.stream_index===i));
    assert.match(av[out.streams.indexOf(video)][0].flags,/K/);
    for (const track of av) {
        for (let i=1;i<track.length;i++) assert.ok(+track[i].pts_time >= +track[i-1].pts_time);
    }
    assert.equal(av.length,sound ? 2 : 1);
    if (sound) assert.ok(Math.abs(+av[0].at(-1).pts_time - +av[1].at(-1).pts_time)<0.4);
    execFileSync('ffmpeg',['-v','error','-xerror','-i',file,'-f','null','-'],{timeout:30000});
    return video;
}
module.exports = {lab,until,inspect};
