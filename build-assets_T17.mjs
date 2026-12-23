// The generated files are committed so Go builds do not need npm or a CDN.
import {mkdirSync, readFileSync, writeFileSync} from 'node:fs';
import {build} from 'esbuild';

const out = 'www/assets';
mkdirSync(out, {recursive: true});
const read = file => readFileSync('node_modules/' + file, 'utf8');
const notices = [];
for (const [name, files] of Object.entries({
    'monaco-editor': ['LICENSE', 'ThirdPartyNotices.txt'],
    'marked': ['LICENSE.md'],
    'dompurify': ['LICENSE'],
    'hls.js': ['LICENSE'],
    '@svta/cml-cmcd': ['LICENSE'],
    '@svta/cml-id3': ['LICENSE'],
    '@svta/cml-structured-field-values': ['LICENSE'],
    'eventemitter3': ['LICENSE'],
    'url-toolkit': ['LICENSE'],
    'js-yaml': ['LICENSE'],
    'qrcodejs': ['LICENSE'],
    'vis-network': ['LICENSE-MIT', 'LICENSE-APACHE-2.0'],
    '@babel/runtime-corejs3': ['LICENSE'],
    'core-js-pure': ['LICENSE'],
    'style-inject': ['LICENSE'],
    'vis-data': ['LICENSE-MIT'],
    'vis-util': ['LICENSE-MIT'],
    'keycharm': ['LICENSE-MIT'],
    '@egjs/hammerjs': ['LICENSE.md'],
    'component-emitter': ['license'],
    'uuid': ['LICENSE.md'],
})) {
    notices.push(name, ...files.map(file => read(name + '/' + file).replace(/\s+$/gm, '')));
}
writeFileSync(out + '/LICENSES.txt', notices.join('\n\n') + '\n');

for (const [name, source] of Object.entries({
    'hls': 'hls.js/dist/hls.min.js',
    'yaml': 'js-yaml/dist/js-yaml.min.js',
    'qr': 'qrcodejs/qrcode.min.js',
    'network': 'vis-network/standalone/umd/vis-network.min.js',
})) {
    const js = read(source).replace(/^\/\/# sourceMappingURL=.*/gm, '').trimEnd();
    writeFileSync(out + '/' + name + '_T17.js', js + '\n');
}

// Only the YAML editor is used. Keep the worker and icon font on the same origin.
const options = {bundle: true, minify: true, format: 'iife', legalComments: 'inline', supported: {'template-literal': false}};
await build({
    ...options,
    stdin: {
        contents: `import 'monaco-editor/esm/vs/basic-languages/yaml/yaml.contribution.js';
                   export * from 'monaco-editor/esm/vs/editor/edcore.main.js';`,
        resolveDir: process.cwd(),
    },
    globalName: 'monaco',
    loader: {'.ttf': 'dataurl'},
    outfile: out + '/editor_T17.js',
});
await build({
    ...options,
    entryPoints: ['monaco-editor/esm/vs/editor/editor.worker.js'],
    outfile: out + '/worker_T17.js',
});
