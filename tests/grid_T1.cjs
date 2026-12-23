const test = require('node:test');
const assert = require('node:assert/strict');
const {lab} = require('./lab_T1.cjs');

const gap = 6;
const ratio = 16 / 9;
function near(actual, expected) {
    assert.ok(Math.abs(actual - expected) < 1, `expected ${expected}, got ${actual}`);
}

async function checkLayout(p, n, width, height, phone, custom) {
    await p.setViewportSize({width, height});
    const {rects, available, scrollWidth, scrollHeight, background} = await p.evaluate(async () => {
        scrollTo(0, 0);
        await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
        const root = document.documentElement;
        return {
            rects: Array.from(document.querySelectorAll('video'), v => v.getBoundingClientRect().toJSON()),
            available: root.clientWidth,
            scrollWidth: root.scrollWidth,
            scrollHeight: root.scrollHeight,
            background: getComputedStyle(document.body).backgroundColor
        };
    });
    assert.equal(rects.length, n);
    assert.equal(background, 'rgb(0, 0, 0)');
    assert.equal(scrollWidth, available);
    const rows = [];
    for (const r of rects) {
        assert.ok(r.left >= -1 && r.right <= available + 1);
        if (!phone && !custom) assert.ok(r.top >= -1 && r.bottom <= height + 1);
        near(r.width, rects[0].width);
        near(r.height, r.width / ratio);
        if (!rows.length || r.top !== rows.at(-1)[0].top) {
            if (rows.length) near(r.top - rows.at(-1)[0].bottom, gap);
            rows.push([]);
        }
        const row = rows.at(-1);
        if (row.length) near(r.left - row.at(-1).right, gap);
        row.push(r);
    }
    for (const row of rows) near(row[0].left + row.at(-1).right, available);
    if (phone) {
        assert.equal(rows.length, n);
        near(rects[0].width, available);
        near(rects[0].top, 0);
        near(scrollHeight, Math.max(height, rects.at(-1).bottom));
        if (rects.at(-1).bottom > height + 1) {
            const bottom = await p.evaluate(() => {
                scrollTo(0, document.documentElement.scrollHeight);
                return [...document.querySelectorAll('video')].at(-1).getBoundingClientRect().bottom;
            });
            near(bottom, height);
        }
    } else if (custom) {
        assert.deepEqual(rows.map(row => row.length), [2, 2]);
    } else {
        assert.equal(scrollHeight, height);
        near(rects[0].top + rects.at(-1).bottom, height);
        // No other column count can fit larger players in the viewport.
        for (let c = 1; c <= n; c++) {
            const larger = rects[0].width + 1;
            const count = Math.ceil(n / c);
            assert.ok(c * larger + (c - 1) * gap > width ||
                count * larger / ratio + (count - 1) * gap > height);
        }
    }
}

for (const custom of ['', '50%', '500px']) test('@visual stream grid and phone rotation ' + (custom || 'auto'), async t => {
    const {page} = await lab(t);
    const p = await page();
    const sockets = [];
    p.on('websocket', ws => {
        if (new URL(ws.url()).searchParams.get('src') === 'a') sockets.push(ws);
    });
    const counts = custom ? [4] : Array.from({length:16}, (_, i) => i + 1);
    for (const n of counts) {
        const query = new URLSearchParams({mode:'mse', background:'false'});
        if (custom) query.set('width', custom);
        for (let i = 0; i < n; i++) query.append('src', i === 0 || i === n - 1 ? 'a' : 'missing' + i);
        sockets.length = 0;
        await p.goto('/stream.html?' + query);
        await p.waitForFunction(() => {
            const videos = document.querySelectorAll('video');
            return videos[0]?.videoWidth && videos[videos.length - 1].videoWidth;
        }, null, {timeout:15000});
        const original = await p.locator('video').elementHandles();
        await checkLayout(p, n, 1280, 720, false, custom);
        for (const [w, h] of [[390,650], [390,844], [844,390], [600,800], [960,480]]) {
            await checkLayout(p, n, w, h, true, custom);
        }
        if (!custom) {
            await checkLayout(p, n, 601, 800, false);
            await checkLayout(p, n, 960, 481, false);
            await checkLayout(p, n, 961, 480, false);
        }
        await checkLayout(p, n, 1280, 720, false, custom);
        assert.ok(await p.evaluate(videos => videos.every((v, i) => v === document.querySelectorAll('video')[i]), original));
        assert.equal(sockets.length, Math.min(2, n));
        assert.ok(sockets.every(ws => !ws.isClosed()));
    }
});
