const test = require('node:test');
const assert = require('node:assert/strict');
const {lab, until} = require('./lab_T1.cjs');

async function logText(page) {
    return page.evaluate(() => fetch('/api/log', {cache:'no-store'}).then(r => r.text()));
}

test('health is the only unauthenticated web endpoint and reports camera state', async t => {
    const {page, url} = await lab(t, false, false, {username:'admin', localAuth:true});
    const p = await page();
    await p.goto('/');
    const health = await p.evaluate(() => fetch('/api/health', {cache:'no-store'}).then(async r => ({status:r.status, body:await r.json()})));
    assert.ok([200, 503].includes(health.status));
    assert.equal(health.body.status, health.status === 200 ? 'ok' : 'error');
    assert.deepEqual(Object.keys(health.body.streams).sort(), ['a', 'b']);
    assert.equal(await fetch(url + '/api/streams', {cache:'no-store'}).then(r => r.status), 401);
});

test('web activity records authenticated HTTP and WebSocket actions with login and IP', async t => {
    const {page} = await lab(t, false, false, {username:'admin', localAuth:true, logLevel:'debug'});
    const p = await page();
    p.setDefaultTimeout(15000);
    await p.goto('/stream.html?src=a&src=b&src=a&src=b&src=a&src=b', {waitUntil:'domcontentloaded'});
    const logs = await until(async () => {
        const text = await logText(p);
        return text.includes('"message":"web request"') &&
            (text.match(/"action":"connect"/g) || []).length >= 6 &&
            text.includes('"message":"web action"') &&
            text.includes('"user":"admin"') &&
            text.includes('"client_ip":"127.0.0.1"') && text;
    });
    assert.match(logs, /"message":"web action"/);
    assert.match(logs, /"action":"connect"/);
    assert.match(logs, /"user":"admin"/);
    assert.match(logs, /"client_ip":"127\.0\.0\.1"/);
});

test('Log page keeps the level column without a level filter', async t => {
    const {page} = await lab(t, false, false, {username:'admin'});
    const p = await page();
    await p.goto('/log.html', {waitUntil:'domcontentloaded'});
    assert.equal(await p.locator('#level').count(), 0);
    const style = await p.locator('table th:nth-child(2)').evaluate(el => {
        const css = getComputedStyle(el);
        return {width:el.getBoundingClientRect().width, minWidth:css.minWidth, whiteSpace:css.whiteSpace};
    });
    assert.ok(style.width >= 88);
    assert.equal(style.minWidth, '88px');
    assert.equal(style.whiteSpace, 'nowrap');
    assert.equal(await p.locator('#reverse').getAttribute('aria-pressed'), 'true');
});
