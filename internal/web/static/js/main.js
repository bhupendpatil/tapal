'use strict';
// Starts the page. Loaded last.

$('write').onclick = () => compose();
$('month-btn').onclick = () => { const show = $('month').hidden; $('month').hidden = !show; $('strip').hidden = show; $('month-btn').setAttribute('aria-expanded', String(show)); };
document.addEventListener('keydown', e => { if (e.key === 'n' && !e.metaKey && !e.ctrlKey && !e.altKey && !document.querySelector('dialog[open]') && !e.target.closest('input, textarea')) { e.preventDefault(); compose(); } });
apply(JSON.parse($('state').textContent));
// LinkedIn just sent the user back here.
const result = new URLSearchParams(location.search).get('linkedin');
if (Object.hasOwn(LOGIN, result ?? '')) { history.replaceState(null, '', '/'); settings(); toast(LOGIN[result](), null, null, 12); }
// Shows posts going out while the page is open.
setInterval(() => { if (!document.hidden && !dragged) api('GET', '/state').then(r => apply(r.state), () => {}); }, 5000);
