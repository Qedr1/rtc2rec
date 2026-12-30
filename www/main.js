document.head.insertAdjacentHTML('beforeend', `
<link rel="icon" href="favicon.ico">
<link rel="apple-touch-icon" href="icons/apple-touch-icon-180x180.png" sizes="180x180">
<link rel="manifest" href="manifest.json" crossorigin="use-credentials">
`);

document.body.insertAdjacentHTML('afterbegin', `
<header>
    <nav>
        <a href="index.html"><b>rtc<span>2</span>rec</b></a>
        <a href="config.html">Config</a>
        <a href="log.html" id="log-nav" hidden>Log</a>
    </nav>
</header>
`);

const logNav = document.getElementById('log-nav');
if (logNav) {
    fetch(new URL('api/log', location.href), {method: 'HEAD', cache: 'no-store'})
        .then(response => { logNav.hidden = !response.ok; })
        .catch(() => { logNav.hidden = true; });
}

{
    const page = location.pathname.split('/').pop() || 'index.html';
    const section = ['archive.html', 'links.html'].includes(page) ? 'index.html' : page;
    const link = Array.from(document.querySelectorAll('header nav a')).find(a => a.getAttribute('href') === section);
    if (link) link.setAttribute('aria-current', page === section ? 'page' : 'location');
}

// Canvas and editor APIs require resolved colors instead of CSS variables.
window.themeColor = name => getComputedStyle(document.documentElement).getPropertyValue('--' + name).trim();

window.setupDialog = (dialog, trigger) => {
    trigger?.addEventListener('click', () => dialog.showModal());
    dialog.querySelector('[data-dialog-close]')?.addEventListener('click', () => dialog.close());
    return dialog;
};

// Load optional, locally bundled tools only when their panel is opened.
window.loadScript = src => new Promise((resolve, reject) => {
    const script = document.createElement('script');
    script.src = src;
    script.onload = resolve;
    script.onerror = () => reject(Error('Could not load ' + src));
    document.head.append(script);
});
