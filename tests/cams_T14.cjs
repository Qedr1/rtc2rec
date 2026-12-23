// function/manage-streams/root/system:go2rtc-web (read)
// GO2RTC_BIN=<build> node --test tests/cams_T14.cjs
// Local lab, Playwright and FFmpeg. The lab removes the streams and private archive.
const test = require('node:test');
const assert = require('node:assert/strict');
const {lab,until} = require('./lab_T1.cjs');

test('@visual Cameras, Map and Stream stay together before the playback modes', async t => {
    const {page} = await lab(t);
    const p = await page();
    p.setDefaultTimeout(7500);
    await p.goto('/');
    await p.locator('#count').filter({hasText:'2'}).waitFor();
    const map = p.getByRole('button',{name:'Map'});
    const stream = p.getByRole('button',{name:'stream',exact:true});
    for (const width of [320,370,371,390,720,721,860,861,1280,1920]) {
        await p.setViewportSize({width,height:800});
        const [title,icon,play,modes] = await Promise.all([
            p.locator('.all').boundingBox(), map.boundingBox(), stream.boundingBox(),
            p.getByRole('group',{name:'Modes'}).boundingBox(),
        ]);
        assert.ok(title.x+title.width<=icon.x && icon.x+icon.width<=play.x, 'order at '+width);
        for (const control of [title,icon,play]) {
            assert.ok(Math.abs(control.y+control.height/2-play.y-play.height/2)<1, 'alignment at '+width);
        }
        assert.ok(play.x+play.width<=width && modes.x+modes.width<=width, 'bounds at '+width);
        if (width<=720) assert.ok(modes.y>=play.y+play.height, 'second row at '+width);
        else assert.ok(modes.x>=play.x+play.width && modes.y<play.y+play.height, 'right side at '+width);
    }
    await map.press('Tab');
    assert.ok(await stream.evaluate(button=>button===document.activeElement));
});

for (const [width, columns] of [[320,1],[390,1],[659,1],[660,2],[1011,2],[1012,3],[1280,3],[1920,3]]) test('@visual camera list and actions at ' + width, async t => {
    const {page, call} = await lab(t);
    const p = await page();
    p.setDefaultTimeout(6000);
    await p.setViewportSize({width, height:800});
    const name = 'Front & back #1 <test> ' + 'x'.repeat(70);
    await call('streams?name=' + encodeURIComponent(name) + '&src=rtsp://127.0.0.1:1/test', undefined, 200, 'PUT');
    await p.goto('/');
    const cards = p.getByRole('article');
    await cards.nth(2).waitFor();
    assert.equal(await p.locator('.all small').innerText(),'3');
    assert.equal(await p.locator('body').evaluate(el=>getComputedStyle(el).backgroundColor),'rgb(8, 20, 36)');
    assert.equal(await p.locator('.controls .primary').evaluate(el=>getComputedStyle(el).backgroundColor),'rgb(67, 222, 209)');
    const grid = await p.locator('#streams').boundingBox();
    const boxes = await cards.evaluateAll(list=>list.map(el=>el.getBoundingClientRect().toJSON()));
    assert.equal(boxes.filter(b=>b.y===boxes[0].y).length,columns);
    assert.equal(boxes[0].left,grid.x);
    assert.ok(Math.abs(boxes[columns-1].right-(grid.x+grid.width)) < 1);
    if (width>=1120) assert.equal(boxes[0].width,348);
    for (const [i,box] of boxes.entries()) {
        for (const next of boxes.slice(i+1)) assert.ok(box.right < next.left || box.bottom < next.top);
    }
    const tabs = await p.locator('nav a').evaluateAll(tabs=>tabs.map(tab=>tab.offsetTop));
    assert.equal(new Set(tabs).size,1);
    for (const id of ['a','b',name]) {
        const camera = cards.filter({has:p.getByRole('link',{name:id,exact:true})});
        const link = camera.getByRole('link',{name:id,exact:true});
        await link.waitFor();
        const status = camera.getByRole('img',{name:id === name ? 'Offline' : 'Online'});
        await status.waitFor({timeout:15000});
        const label = await link.boundingBox();
        const badge = await camera.locator('.record-state').boundingBox();
        const edge = await camera.boundingBox();
        assert.ok(badge.x + badge.width <= edge.x + edge.width);
        if (id===name) assert.ok(badge.y >= label.y + label.height);
        else assert.ok(badge.x >= label.x + label.width && badge.y < label.y + label.height);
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
            assert.ok(hit.y >= Math.max(label.y + label.height, badge.y + badge.height));
            assert.ok(hit.x >= edge.x && hit.x + hit.width <= edge.x + edge.width);
            assert.ok(Math.abs(hit.width - 36) < 0.01 && Math.abs(hit.height - 36) < 0.01);
            if (last) {
                assert.equal(hit.y,last.y);
                assert.ok(hit.x >= last.x + last.width + (action === 'delete' ? 6 : 0));
            }
            last = hit;
        }
    }
    assert.ok(await p.evaluate(()=>document.documentElement.scrollWidth <= innerWidth));
    const a = p.locator('article[data-id=a]');
    const border = color => p.waitForFunction(value =>
        getComputedStyle(document.querySelector('article[data-id=a]')).borderTopColor === value, color);
    const original = await a.boundingBox();
    const idle = await a.evaluate(el=>getComputedStyle(el).borderTopColor);
    const accent = 'rgb(67, 222, 209)';
    assert.notEqual(idle,accent);
    await a.hover();
    await border(accent);
    assert.deepEqual(await a.boundingBox(),original);
    await p.mouse.move(0,0);
    await border(idle);
    await a.locator('.viewer').focus();
    await p.keyboard.press('Tab');
    await border(accent);
    assert.ok(await a.evaluate(el=>el.contains(document.activeElement)));
    await a.getByRole('checkbox',{name:'Select a',exact:true}).check();
    await p.mouse.move(0,0);
    await p.locator('#selectall').focus();
    await border(accent);
    assert.equal(await a.evaluate(el=>getComputedStyle(el).backgroundColor),'rgb(17, 43, 64)');
    const title = a.getByRole('link',{name:'a',exact:true});
    if (width <= 640) await title.click();
    else await title.press('Enter');
    await p.waitForURL('**/stream.html?src=a');
    await p.waitForFunction(()=>document.querySelector('video')?.currentTime > 0, null, {timeout:15000});
});

for (const width of [375,1280]) test('@visual map refresh, close and reopen at '+width,async t=>{
    const {page,call}=await lab(t,false,false,{basePath:'/cams'});
    const p=await page();
    p.setDefaultTimeout(10000);
    await p.setViewportSize({width,height:800});
    await p.goto('/cams/');
    const first=p.locator('article[data-id=a]');
    await first.locator('.viewer').check();
    await first.getByLabel('Full record').check();
    await until(async()=> (await call('record?src=a')).state==='recording');
    const map=p.getByRole('button',{name:'Map'});
    const canvas=p.locator('#network canvas');
    const graph=r=>r.url().endsWith('/api/streams.dot');
    const initial=p.waitForResponse(graph);
    await map.click();
    assert.match(await (await initial).text(),/producer/);
    await canvas.waitFor();
    assert.ok(await canvas.evaluate(c=>c.clientWidth<=innerWidth && c.clientHeight<=innerHeight));
    const refresh=p.waitForResponse(graph);
    await canvas.hover();
    await p.mouse.wheel(0,-100);
    assert.ok((await refresh).ok());
    assert.equal(await p.locator('#map-dialog output').textContent(),'');
    await p.keyboard.press('Escape');
    await canvas.waitFor({state:'detached'});
    assert.ok(await first.locator('.viewer').isChecked());
    assert.equal(await p.locator('#selectall').isChecked(),false);
    await map.press('Enter');
    await canvas.waitFor();
    await p.getByRole('button',{name:'Close'}).click();
    await canvas.waitFor({state:'detached'});
    await assert.rejects(p.waitForRequest(graph,{timeout:5500}),{name:'TimeoutError'});
    await p.getByRole('button',{name:'stream',exact:true}).click();
    await p.waitForURL('**/stream.html?*');
    assert.deepEqual(new URL(p.url()).searchParams.getAll('src'),['a']);
});
