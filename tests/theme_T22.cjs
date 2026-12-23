// Local UI (read) — GO2RTC_BIN=<build> node --test tests/theme_T22.cjs
// Each route uses lab_T1's temporary configuration and loopback server under a prefix.
const test = require('node:test');
const assert = require('node:assert/strict');
const {lab} = require('./lab_T1.cjs');

const routes = {
    'manage-streams': ['index', 'add', 'links'],
    'manage-recording': ['record'],
    'view-recordings': ['records_T3'],
    navigation: ['config', 'log', 'net'],
    'view-streams': ['stream', 'hls', 'webrtc', 'webrtc-mic', 'webrtc-sync'],
    webtorrent: ['webtorrent/'],
};
for (const [domain, pages] of Object.entries(routes)) {
    test('@visual function/' + domain + '/root/system:go2rtc-web responsive theme', async t => {
        const {page} = await lab(t, false, false, {basePath:'/cams'});
        const p = await page();
        p.setDefaultTimeout(10000);
        for (const name of pages) {
            const route = name.endsWith('/') ? name : name + '.html?src=a&media=video&mode=mse';
            await p.goto('/cams/' + route, {waitUntil:'domcontentloaded'});
            const player = domain==='view-streams' || domain==='webtorrent';
            if (name==='add') {
                await p.locator('#stream').click();
                await p.locator('#stream-form').waitFor();
            }
            if (name==='record') await p.locator('#camera').waitFor();
            if (name==='config') await p.locator('.monaco-editor.vs-dark').first().waitFor();
            if (name==='net') await p.locator('#network canvas').waitFor();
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
