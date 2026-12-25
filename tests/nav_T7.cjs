// Navigation (read) — node --test tests/nav_T7.cjs
const test = require('node:test');
const assert = require('node:assert/strict');
const {lab} = require('./lab_T1.cjs');

for (const width of [375, 1280]) test('@visual active navigation and recording status at '+width, async t => {
    const {page} = await lab(t, false, false, {username:'admin'});
    const p = await page();
    p.setDefaultTimeout(5000);
    await p.setViewportSize({width,height:800});
    async function selected(name) {
        const active = p.locator('nav [aria-current]');
        await p.locator('header nav').waitFor({timeout:15000});
        assert.deepEqual(await active.allTextContents(),[name],p.url());
        const accent = name==='rtc2rec' ? active.locator('b span') : active;
        assert.equal(await accent.evaluate(a=>getComputedStyle(a).color),'rgb(67, 222, 209)');
        assert.ok(await active.isVisible());
        assert.ok(await p.locator('nav').evaluate(n=>n.scrollWidth<=n.clientWidth));
    }
    await p.goto('/');
    assert.equal(await p.title(),'rtc2rec');
    await selected('rtc2rec');
    const badge = p.locator('article[data-id=b] .record-state');
    await badge.hover();
    assert.ok(await badge.evaluate(el=>el.tabIndex < 0 && !el.closest('a,button') &&
        getComputedStyle(el).textDecorationLine === 'none'));
    const home = p.url();
    await badge.click();
    assert.equal(p.url(),home);
    const sections = ['rtc2rec','Config','Log'];
    assert.deepEqual(await p.locator('nav a').allTextContents(),sections);
    for (const section of sections.slice(1)) {
        await p.locator('nav').getByRole('link',{name:section,exact:true}).click();
        await selected(section);
        assert.equal(await p.title(),section+' - rtc2rec');
    }
    assert.equal(new URL(p.url()).pathname,'/log.html');
    await p.locator('nav').getByRole('link',{name:'rtc2rec',exact:true}).click();
    await selected('rtc2rec');
    await p.locator('article[data-id=a]').getByRole('link',{name:'links'}).click();
    await selected('rtc2rec');
    await p.goto('/records_T3.html?src=a&path=2025');
    await selected('rtc2rec');
    await p.locator('nav a[aria-current]').hover();
    await selected('rtc2rec');
});
