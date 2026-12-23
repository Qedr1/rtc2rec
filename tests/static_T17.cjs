// function/static/root/system:go2rtc-web and function/webtorrent/root/system:go2rtc-web
// GO2RTC_BIN=<build> node --test tests/static_T17.cjs
// Uses lab_T1's private config, local FFmpeg streams, Playwright and cleanup.
const test = require('node:test');
const assert = require('node:assert/strict');
const {lab} = require('./lab_T1.cjs');

async function local(t, basePath = '', options = {}) {
    const {page, url} = await lab(t, false, !!options.localTracker, {
        basePath, ...options,
        proxy:{server:'http://127.0.0.1:1', bypass:'127.0.0.1'},
    });
    const p = await page();
    p.setDefaultTimeout(15000);
    const external = new Set();
    p.context().on('request', r => {
        const u = new URL(r.url());
        if (['http:', 'https:'].includes(u.protocol) && u.origin !== url) external.add(u.origin);
    });
    t.after(() => assert.deepEqual([...external], []));
    return {p, base:url + basePath + '/'};
}

for (const prefix of ['', '/cams']) {
    test('local manifest and decoded icons at ' + (prefix || '/'), async t => {
        const {p, base} = await local(t, prefix);
        for (const route of ['', 'stream.html?src=a&mode=mse']) {
            await p.goto(base + route);
            const manifest = await p.locator('link[rel=manifest]').evaluate(el => el.href);
            assert.equal(manifest, base + 'manifest.json');
            const icons = await p.evaluate(async href => {
                const data = await (await fetch(href)).json();
                const paths = [...data.icons.map(i => new URL(i.src, href).href),
                    ...Array.from(document.querySelectorAll('link[rel=icon],link[rel=apple-touch-icon]'), el => el.href)];
                const widths = await Promise.all(paths.map(async src => {
                    const image = new Image();
                    image.src = src;
                    await image.decode();
                    return image.naturalWidth;
                }));
                return {name:data.name, paths, widths};
            }, manifest);
            assert.equal(icons.name, 'rtc2rec');
            assert.ok(icons.paths.every(src => src.startsWith(base)));
            assert.equal(icons.widths.length, 4);
            for (const w of [180, 192, 512]) assert.ok(icons.widths.includes(w));
        }
    });
}

test('other UI pages load without external HTTP requests', async t => {
    const {p, base} = await local(t, '/cams');
    for (const route of ['config', 'log', 'records_T3', 'webrtc', 'webrtc-mic', 'webrtc-sync']) {
        const response = await p.goto(base + route + '.html?src=a&media=video', {waitUntil:'domcontentloaded'});
        assert.equal(response.status(), 200);
        assert.match(await p.title(), /rtc2rec$/);
    }
});

test('configuration editor loads local YAML support and worker', async t => {
    const {p, base} = await local(t, '/cams', {username:'admin',localAuth:true});
    const worker = p.waitForEvent('worker');
    await p.goto(base + 'config.html');
    await p.locator('#file summary').click();
    await p.waitForFunction(() => window.monaco?.editor.getModels()[0]?.getValue().includes('streams:'));
    assert.equal(new URL((await worker).url()).origin, new URL(base).origin);
    await p.evaluate(() => monaco.editor.getModels()[0].setValue('streams: ['));
    await p.waitForFunction(() => monaco.editor.getModelMarkers({owner:'yaml-lint'}).length > 0);
    await p.evaluate(() => monaco.editor.getModels()[0].setValue(''));
    await p.locator('#suggest').click();
    await p.locator('.suggest-widget .monaco-list-row').first().waitFor();
    assert.ok(await p.evaluate(async () => (await document.fonts.load('16px codicon')).length > 0));
});

test('local network graph', async t => {
    const {p, base} = await local(t);
    await p.goto(base);
    await p.getByRole('button',{name:'Map'}).click();
    await p.locator('#network canvas').waitFor();
});

test('local HomeKit QR code', async t => {
    const {p, base} = await local(t, '', {homekit:true});
    await p.goto(base + 'links.html?src=a');
    await p.waitForFunction(() => document.querySelector('#homekit-qrcode img')?.naturalWidth > 0);
});

test('local HLS player plays video', async t => {
    const {p, base} = await local(t);
    await p.goto(base + 'hls.html?src=a&mp4');
    await p.waitForFunction(() => document.querySelector('video').currentTime > 0);
});

test('WebTorrent link opens the embedded viewer under the API prefix', async t => {
    const {p, base} = await local(t, '/cams', {localTracker:true});
    // Some Firefox builds lack WebRTC H.264. Exercise the same viewer with Opus there.
    await p.goto(base);
    const video = await p.evaluate(() => RTCRtpReceiver.getCapabilities('video').codecs
        .some(c => c.mimeType.toLowerCase() === 'video/h264'));
    await p.goto(base + 'links.html?src=' + (video ? 'a' : 'tone'));
    await p.locator('#shareadd').click();
    await p.waitForFunction(() => document.querySelector('#shareget').dataset.auth);
    const link = new URL(await p.locator('#shareget').evaluate(a => a.href));
    assert.equal(link.origin + link.pathname, base + 'webtorrent/');
    const params = new URLSearchParams(link.hash.slice(1));
    assert.ok(params.get('share') && params.get('pwd'));
    assert.equal(params.get('media'), 'video audio');
    // Use the application's own tracker instead of registering on a public tracker.
    params.set('tr', base.replace('http:', 'ws:') + 'api/webtorrent');
    if (!video) params.set('media', 'audio');
    link.hash = params.toString();
    await p.goto(link.href);
    await p.waitForFunction(video => {
        const player = document.querySelector('#video');
        return player.currentTime > 0 && (video ? player.videoWidth > 0 : player.srcObject.getAudioTracks().length);
    }, video, {timeout:30000});
});
