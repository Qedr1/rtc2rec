document.head.insertAdjacentHTML('beforeend', `
<link rel="icon" href="favicon.ico">
<link rel="apple-touch-icon" href="icons/apple-touch-icon-180x180.png" sizes="180x180">
<link rel="manifest" href="manifest.json" crossorigin="use-credentials">
`);

document.body.insertAdjacentHTML('afterbegin', `
<header>
    <nav>
        <a href="index.html"><b>rtc<span>2</span>rec</b></a>
        <a href="add.html">Add</a>
        <a href="config.html">Config</a>
        <a href="record.html">Record</a>
        <a href="log.html">Log</a>
        <a href="net.html">Map</a>
    </nav>
</header>
`);

{
    const page = location.pathname.split('/').pop() || 'index.html';
    const section = page === 'records_T3.html' ? 'record.html' : page === 'links.html' ? 'index.html' : page;
    const link = Array.from(document.querySelectorAll('header nav a')).find(a => a.getAttribute('href') === section);
    if (link) link.setAttribute('aria-current', page === section ? 'page' : 'location');
}

// Canvas and editor APIs require resolved colors instead of CSS variables.
window.themeColor = name => getComputedStyle(document.documentElement).getPropertyValue('--' + name).trim();
