// Log access and filters — GO2RTC_BIN=<build> node --test tests/log_T32.cjs
const test = require('node:test');
const assert = require('node:assert/strict');
const {lab, until} = require('./lab_T1.cjs');

test('admin log page records camera debug and web client IP', async t => {
    const {page, call} = await lab(t, false, false, {username:'admin', logLevel:'debug'});
    const p = await page();
    p.setDefaultTimeout(10000);
    await call('record?probe');
    await p.goto('/log.html');
    await p.locator('#log tr').first().waitFor();
    await until(async () => (await p.locator('#log tr.debug').count()) > 0);

    assert.ok(await p.locator('#log-nav').isVisible());
    assert.match(await p.locator('#log').innerText(), /client_ip=127\.0\.0\.1/);

    await p.locator('#level').selectOption('debug');
    const levels = await p.locator('#log tr td:nth-child(2)').allTextContents();
    assert.ok(levels.length > 0);
    assert.ok(levels.every(level => level.toLowerCase() === 'debug'));

    await p.locator('#level').selectOption('all');
    await p.locator('#search').fill('client_ip=127.0.0.1');
    const rows = await p.locator('#log tr').count();
    assert.ok(rows > 0);
    assert.ok((await p.locator('#log').innerText()).includes('client_ip=127.0.0.1'));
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
