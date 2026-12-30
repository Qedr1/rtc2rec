// Log access and filters — GO2RTC_BIN=<build> node --test tests/log_T32.cjs
const test = require('node:test');
const assert = require('node:assert/strict');
const {lab, until} = require('./lab_T1.cjs');

test('admin log page records camera debug and web client IP', async t => {
    const {page, call} = await lab(t, false, false, {username:'admin', logLevel:'debug'});
    const p = await page();
    p.setDefaultTimeout(10000);
    await call('record?probe');
    await p.goto('/stream.html?src=a');
    await p.goto('/log.html');
    await p.locator('#log tr').first().waitFor();
    await until(async () => (await p.locator('#log tr.debug').count()) > 0);
    await until(async () => (await p.locator('#log tr').filter({hasText:'web action'}).count()) > 0);
    assert.equal(await p.locator('#log tr').filter({hasText:'web action'}).first().getAttribute('class'), 'debug');

    assert.ok(await p.locator('#log-nav').isVisible());
    assert.match(await p.locator('#log').innerText(), /client_ip=127\.0\.0\.1/);
    assert.equal(await p.locator('.toolbar #from, .toolbar #to').count(), 0);
    assert.ok(await p.locator('#date-filter').isVisible());

    await p.locator('#search').fill('client_ip=127.0.0.1');
    const rows = await p.locator('#log tr').count();
    assert.ok(rows > 0);
    assert.ok((await p.locator('#log').innerText()).includes('client_ip=127.0.0.1'));

    const range = await p.evaluate(async () => {
        const rows = (await (await fetch('/api/log', {cache:'no-store'})).text()).trim().split('\n')
            .filter(Boolean).map(line => JSON.parse(line)).map(line =>
                typeof line.time === 'number' ? line.time : Number(line.time)).filter(Number.isFinite);
        const local = time => {
            const date = new Date(time);
            const pad = value => String(value).padStart(2, '0');
            return date.getFullYear() + '-' + pad(date.getMonth() + 1) + '-' + pad(date.getDate()) +
                'T' + pad(date.getHours()) + ':' + pad(date.getMinutes()) + ':' + pad(date.getSeconds());
        };
        return {from:local(Math.min(...rows)), to:local(Math.max(...rows) + 1000)};
    });
    await p.locator('#date-filter').click();
    await p.locator('#date-dialog').waitFor({state:'visible'});
    const dialogBox = await p.locator('#date-dialog').boundingBox();
    const viewport = p.viewportSize();
    assert.ok(dialogBox.width < viewport.width);
    assert.equal(await p.locator('#date-dialog #from, #date-dialog #to').count(), 2);
    assert.equal(await p.locator('#from').getAttribute('type'), 'datetime-local');
    assert.equal(await p.locator('#to').getAttribute('type'), 'datetime-local');
    await p.locator('#from').fill(range.from);
    await p.locator('#to').fill(range.to);
    assert.ok(await p.locator('#log tr').count() > 0);
    await p.locator('#from').fill('2999-01-01T00:00');
    assert.equal(await p.locator('#log tr').count(), 0);
    await p.locator('#from').fill('');
    await p.locator('#date-apply').click();
    assert.equal(await p.locator('#date-dialog').isVisible(), false);
});

test('non-admin and unauthenticated users cannot access logs', async t => {
    for (const username of ['operator', '']) {
        const {page, url} = await lab(t, false, false, {username: username || 'admin'});
        if (username === '') {
            assert.equal(await fetch(url + '/api/log', {method:'HEAD'}).then(r => r.status), 401);
            continue;
        }
        const p = await page();
        await p.goto('/');
        assert.ok(await p.locator('#log-nav').isHidden());
        assert.equal(await p.evaluate(() => fetch('api/log', {method:'HEAD'}).then(r => r.status)), 403);
    }
});
