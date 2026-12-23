// Navigation (read) — node --test tests/nav_T7.cjs
const test = require('node:test');
const assert = require('node:assert/strict');
const {lab} = require('./lab_T1.cjs');

for (const width of [375, 1280]) test('@visual active navigation and recording links at '+width, async t => {
    const {page} = await lab(t);
    const p = await page();
    p.setDefaultTimeout(5000);
    await p.setViewportSize({width,height:800});
    async function selected(name) {
        const active = p.locator('nav [aria-current]');
        await p.locator('header nav').waitFor({timeout:15000});
        assert.deepEqual(await active.allTextContents(),[name],p.url());
        assert.equal(await active.evaluate(a=>getComputedStyle(a).backgroundColor),'rgb(33, 101, 72)');
        assert.ok(await active.isVisible());
        assert.ok(await p.locator('nav').evaluate(n=>n.scrollWidth<=n.clientWidth));
    }
    await p.goto('/');
    assert.equal(await p.title(),'rtc2rec');
    await selected('rtc2rec');
    await p.locator('tr[data-id=b] .record-state').click();
    assert.equal(new URL(p.url()).pathname,'/record.html');
    await p.locator('#title').filter({hasText:/^b$/}).waitFor();
    await selected('record');
    for (const section of ['add','config','record','log','net','rtc2rec']) {
        await p.locator('nav').getByRole('link',{name:section,exact:true}).click();
        await selected(section);
    }
    await p.locator('tr[data-id=a]').getByRole('link',{name:'links'}).click();
    await selected('rtc2rec');
    await p.goto('/records_T3.html?src=a&path=2025');
    await selected('record');
    await p.locator('nav a[aria-current]').hover();
    await selected('record');
});
