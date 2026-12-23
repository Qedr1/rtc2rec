// function/manage-config/root/system:api (read/write). Private lab on loopback and Unix socket.
// GO2RTC_BIN=<build> node --test tests/config_T25.cjs
const assert = require('node:assert/strict');
const fs = require('node:fs');
const http = require('node:http');
const test = require('node:test');
const {lab,until} = require('./lab_T1.cjs');

function request(url, socketPath, headers, method, body) {
    return new Promise((resolve,reject) => {
        const req = http.request(url, {method, socketPath, headers, signal:AbortSignal.timeout(10000)}, response => {
            let text = '';
            response.setEncoding('utf8');
            response.on('data', chunk => text += chunk);
            response.on('end', () => resolve({status:response.statusCode,text}));
            response.on('error',reject);
        });
        req.on('error',reject);
        req.end(body);
    });
}

for (const [username,localAuth] of [['admin',false],['admin',true],['operator',false],['',false]]) {
    test('config access: '+(username || 'disabled')+' local_auth='+localAuth, async t => {
        const basePath = '/cams';
        const {url,config,headers,socket} = await lab(t,false,false,{username, localAuth, basePath, unix:true});
        const endpoint = url+basePath+'/api/config';
        const read = () => fs.readFileSync(config,'utf8');
        const wrong = {Authorization:'Basic '+Buffer.from('admin:wrong').toString('base64')};
        for (const socketPath of [undefined,socket]) {
            for (const credentials of [{},wrong,headers]) {
                const authenticated = credentials===headers && !!username;
                const admin = authenticated && username==='admin';
                const before = read();
                const denied = localAuth && !authenticated ? 401 : 403;
                const head = await request(endpoint,socketPath,credentials,'HEAD');
                assert.equal(head.status,admin ? 204 : denied);
                assert.equal(head.text,'');
                const get = await request(endpoint,socketPath,credentials,'GET');
                assert.equal(get.status,admin ? 200 : denied);
                if (admin) assert.ok(get.text===before);
                else assert.ok(!get.text.includes('streams:'));
                const replacement = before+'\n# saved\n';
                const post = await request(endpoint,socketPath,credentials,'POST',replacement);
                assert.equal(post.status,admin ? 200 : denied);
                assert.ok(read()===(admin ? replacement : before));
                const value = socketPath ? 'unix' : 'tcp';
                const patch = await request(endpoint,socketPath,credentials,'PATCH','test_marker: '+value+'\n');
                assert.equal(patch.status,admin ? 200 : denied);
                assert.ok(admin ? read().includes('test_marker: '+value) : read()===before);
            }
        }
    });
}

test('editor: concurrent changes block saves, valid edits survive restart', async t => {
    const {page,config,call} = await lab(t,false,false,{username:'admin',localAuth:true});
    const p = await page();
    p.setDefaultTimeout(10000);
    async function edit() {
        await p.goto('/config.html');
        await p.locator('#file summary').click();
        await p.waitForFunction(()=>!document.getElementById('save').disabled);
        await p.evaluate(()=>{
            const model = monaco.editor.getModels()[0];
            model.setValue(model.getValue()+'\n# saved in editor\n');
        });
        await p.locator('#file summary').click();
        await p.locator('#file summary').click();
    }
    async function save(expected) {
        const pending = p.waitForEvent('dialog');
        const click = p.locator('#save').click();
        const dialog = await pending;
        const message = dialog.message();
        await dialog.accept();
        await click;
        assert.match(message,expected);
    }
    await edit();
    await call('record/config',{...await call('record/config'),retention:'72'});
    await save(/changed from another place/);
    assert.ok(!fs.readFileSync(config,'utf8').includes('# saved in editor'));
    await edit();
    const restart = p.waitForRequest(r=>r.url().endsWith('/api/restart') && r.method()==='POST');
    await save(/^OK$/);
    await restart;
    await until(async()=> (await call('record/config').catch(()=>null))?.retention==='72');
    assert.ok(fs.readFileSync(config,'utf8').includes('# saved in editor'));
});
