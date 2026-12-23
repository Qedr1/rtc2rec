// function/manage-streams/root/system:go2rtc-web (read)
// GO2RTC_BIN=<build> node --test tests/cams_T14.cjs
// Local lab, Playwright and FFmpeg. The lab removes the streams and private archive.
const test = require('node:test');
const assert = require('node:assert/strict');
const {lab} = require('./lab_T1.cjs');

for (const width of [320, 375, 520, 640, 641, 1280]) test('@visual camera list and actions at ' + width, async t => {
    const {page, call} = await lab(t);
    const p = await page();
    p.setDefaultTimeout(6000);
    await p.setViewportSize({width, height:800});
    const name = 'Front & back #1 <test> ' + 'x'.repeat(70);
    await call('streams?name=' + encodeURIComponent(name) + '&src=rtsp://127.0.0.1:1/test', undefined, 200, 'PUT');
    await p.goto('/');
    await p.locator('tbody tr').first().waitFor();
    assert.deepEqual(await p.locator('th').allTextContents(), ['Cams','Record']);
    const header = await p.locator('thead tr').boundingBox();
    const first = await p.locator('tbody tr').first().boundingBox();
    assert.ok(Math.abs(header.width - first.width) < 1);
    const tabs = await p.locator('nav a').evaluateAll(tabs=>tabs.map(tab=>tab.offsetTop));
    assert.equal(new Set(tabs).size,1);
    for (const id of ['a','b',name]) {
        const row = p.locator('tbody tr').filter({has:p.getByRole('link',{name:id,exact:true})});
        const link = row.getByRole('link',{name:id,exact:true});
        await link.waitFor();
        assert.equal(await row.locator('td').count(),2);
        const camera = row.locator('td').first();
        const status = camera.getByRole('img',{name:id === name ? 'Offline' : 'Online'});
        await status.waitFor({timeout:15000});
        const label = await link.boundingBox();
        const font = await link.evaluate(el=>parseFloat(getComputedStyle(el).fontSize));
        assert.ok(Math.abs(font - 17 * 4 / 3) < 0.01);
        const dot = await status.boundingBox();
        assert.ok(dot.x + dot.width <= label.x && dot.y < label.y + label.height && dot.width > 0);
        assert.equal(await camera.getByRole('link').count(),6);
        assert.equal(await camera.getByRole('button').count(),1);
        assert.equal(await camera.getByRole('link',{name:'net'}).count(),0);
        let last;
        for (const action of ['stream','records','links','info','probe','delete']) {
            const icon = camera.getByRole(action === 'delete' ? 'button' : 'link',{name:action,exact:true});
            assert.equal(await icon.getAttribute('title'),action);
            const svg = await icon.locator('svg').boundingBox();
            const hit = await icon.boundingBox();
            assert.ok(Math.abs(svg.width - 24) < 0.01 && Math.abs(svg.height - 24) < 0.01);
            assert.ok(svg.y >= label.y + label.height);
            assert.ok(Math.abs(hit.width - 36) < 0.01 && Math.abs(hit.height - 36) < 0.01);
            if (last) {
                assert.equal(hit.y,last.y);
                assert.ok(hit.x >= last.x + last.width + (action === 'delete' ? 6 : 0));
            }
            last = hit;
        }
    }
    assert.ok(await p.evaluate(()=>document.documentElement.scrollWidth <= innerWidth));
    const a = p.locator('tr[data-id=a]');
    const title = a.getByRole('link',{name:'a',exact:true});
    if (width <= 640) await title.click();
    else await title.press('Enter');
    await p.waitForURL('**/stream.html?src=a');
    await p.waitForFunction(()=>document.querySelector('video')?.currentTime > 0, null, {timeout:15000});
});
