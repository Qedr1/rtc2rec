// Local UI (read) — GO2RTC_BIN=<build> node --test tests/theme_T22.cjs
// Each route uses lab_T1's temporary configuration and loopback server under a prefix.
const test = require('node:test');
const assert = require('node:assert/strict');
const {lab} = require('./lab_T1.cjs');

const routes = {
    'manage-streams': ['index', 'config', 'links'],
    'manage-recording': ['config'],
    'view-recordings': ['records_T3'],
    navigation: ['config', 'log'],
    'view-streams': ['stream', 'hls', 'webrtc', 'webrtc-mic', 'webrtc-sync'],
    webtorrent: ['webtorrent/'],
};
for (const [domain, pages] of Object.entries(routes)) {
    test('@visual function/' + domain + '/root/system:go2rtc-web responsive theme', async t => {
        const {page} = await lab(t, false, false, {basePath:'/cams',username:domain==='navigation' ? 'admin' : undefined});
        const p = await page();
        p.setDefaultTimeout(10000);
        for (const name of pages) {
            const route = name.endsWith('/') ? name : name + '.html?src=a&media=video&mode=mse';
            await p.goto('/cams/' + route, {waitUntil:'domcontentloaded'});
            const player = domain==='view-streams' || domain==='webtorrent';
            if (name==='config' && domain==='manage-streams') {
                await p.locator('#add summary').click();
                await p.locator('#stream').click();
                await p.locator('#stream-form').waitFor();
            }
            if (name==='config' && domain==='manage-recording') await p.locator('#camera').waitFor();
            if (name==='config' && domain==='navigation') {
                await p.locator('#file summary').click();
                await p.locator('.monaco-editor.vs-dark').first().waitFor();
            }
            if (name==='index') await p.locator('article').first().waitFor();
            if (name==='records_T3') await p.getByText('No recordings').waitFor();
            if (name==='log') await p.locator('#log tr').first().waitFor();
            if (name==='links') await p.getByText('MJPEG source').waitFor();
            if (name==='webtorrent/') await p.locator('#connect').waitFor();
            else if (player) await p.locator('video').first().waitFor();
            for (const width of [320,390,768,1280]) {
                await p.setViewportSize({width,height:800});
                await p.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
                const state = await p.evaluate(()=>{
                    const root = document.documentElement;
                    const css = getComputedStyle(document.body);
                    const video = document.querySelector('video');
                    return {
                        scheme:css.colorScheme, background:css.backgroundColor,
                        accent:css.getPropertyValue('--accent').trim(),
                        overflow:root.scrollWidth>root.clientWidth,
                        navRows:new Set([...document.querySelectorAll('header nav a')].map(a=>a.offsetTop)).size,
                        video:video && video.controls && video.clientWidth===root.clientWidth,
                    };
                });
                assert.equal(state.scheme,'dark',name);
                assert.equal(state.accent,'#43ded1',name);
                assert.equal(state.overflow,false,name+' at '+width);
                if (name==='webtorrent/') assert.equal(state.background,'rgb(8, 20, 36)');
                else if (player) assert.ok(state.video,name);
                else {
                    assert.equal(state.background,'rgb(8, 20, 36)',name);
                    assert.equal(state.navRows,1,name+' at '+width);
                }
            }
        }
    });
}

for (const username of ['admin','operator','']) test('@visual Config sections for '+(username || 'disabled auth'),async t=>{
    const {page,url} = await lab(t,false,false,{username,basePath:'/cams'});
    for (const login of username==='admin' ? [false,true] : [true]) {
        if (username === 'admin' && !login) {
            assert.equal(await fetch(url+'/cams/config.html').then(r=>r.status),401);
            continue;
        }
        const p = await page(login);
        p.setDefaultTimeout(7500);
        const admin = username==='admin' && login;
        const requests = [];
        p.on('request',req=>{
            if (req.method()==='GET' && /api\/config$|assets\/(editor|yaml)_/.test(req.url())) requests.push(req.url());
        });
        const access = p.waitForResponse(r=>r.request().method()==='HEAD' && r.url().endsWith('/api/config'));
        await p.goto('/cams/config.html');
        assert.equal((await access).status(),admin ? 204 : 403);
        if (admin) await p.locator('#file summary').waitFor();
        const titles = await p.locator('summary:visible').allTextContents();
        assert.deepEqual(titles.map(text=>text.trim()),['Recording settings',...admin ? ['Configuration file'] : [],'Add a camera']);
        assert.deepEqual(requests,[]);
        await p.locator('#recording summary').press('Enter');
        await p.locator('tr[data-id=a]').waitFor();
        await p.locator('#add summary').press('Space');
        assert.equal(await p.locator('.sources > button:visible').count(),17);
        await p.locator('#stream').click();
        await p.locator('#stream-form [name=name]').fill('new camera');
        await p.locator('#retention').fill('96');
        for (const id of ['recording','add']) {
            await p.locator('#'+id+' summary').click();
            await p.locator('#'+id+' summary').click();
        }
        assert.equal(await p.locator('#retention').inputValue(),'96');
        assert.equal(await p.locator('#stream-form [name=name]').inputValue(),'new camera');
        assert.deepEqual(requests,[]);
        if (admin) {
            await p.locator('#file summary').click();
            await p.locator('#save:enabled').waitFor();
            assert.ok(requests.some(r=>r.endsWith('api/config')));
        }
        await p.close();
    }
});
