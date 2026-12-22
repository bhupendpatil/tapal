'use strict';
// Starts the page. Loaded last.

$('write').onclick = () => compose();
$('month-btn').onclick = () => { const show = $('month').hidden; $('month').hidden = !show; $('strip').hidden = show; $('month-btn').setAttribute('aria-expanded', String(show)); };
document.addEventListener('keydown', e => { if (e.key === 'n' && !e.metaKey && !e.ctrlKey && !e.altKey && !document.querySelector('dialog[open]') && !e.target.closest('input, textarea')) { e.preventDefault(); compose(); } });
apply(JSON.parse($('state').textContent));
// Shows posts going out while the page is open.
setInterval(() => { if (!document.hidden && !dragged) api('GET', '/state').then(r => apply(r.state), () => {}); }, 5000);
