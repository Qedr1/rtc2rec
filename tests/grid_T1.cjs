const test = require('node:test');
const assert = require('node:assert/strict');
const {lab}=require('./lab_T1.cjs');

test('@visual equal players, maximal area and stable video elements on resize',async t=>{
    const {page}=await lab(t);
    const p=await page();
    for(let n=1;n<=16;n++){
        const query = new URLSearchParams({mode:'mse',background:'false'});
        for(let i=0;i<n;i++) query.append('src',i===0?'a':'missing'+i);
        await p.goto('/stream.html?'+query);
        await p.waitForFunction(()=> document.querySelector('video')?.videoWidth>0,null,{timeout:15000});
        const original=await p.locator('video').first().elementHandle();
        for(const [width,height] of [[1280,720],[375,812],[987,645]]){
            await p.setViewportSize({width,height});
            await p.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
            const rects=await p.locator('video-stream').evaluateAll(nodes=>nodes.map(el=>el.getBoundingClientRect().toJSON()));
            assert.equal(rects.length,n);
            const max = Math.max(...rects.map((_,i)=>Math.min(width/(i+1),height/Math.ceil(n/(i+1))*16/9)));
            for(const [i,r] of rects.entries()){
                assert.ok(Math.abs(r.width-max)<1.1 && Math.abs(r.height-max*9/16)<1.1,JSON.stringify({n,width,height,r,max}));
                assert.ok(r.x>=-1 && r.y>=-1 && r.right<=width+1 && r.bottom<=height+1);
                for(const other of rects.slice(0,i)) assert.ok(r.x>=other.right-1 || r.y>=other.bottom-1);
            }
            assert.ok(await p.evaluate(v=>v===document.querySelector('video') &&
                document.body.scrollHeight<=innerHeight+1 && document.body.scrollWidth<=innerWidth+1,original));
        }
    }
});
