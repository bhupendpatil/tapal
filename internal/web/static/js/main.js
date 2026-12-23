'use strict';
// Starts the page. Loaded last.

$('write').onclick = () => compose();
$('month-btn').onclick = () => { const show = $('month').hidden; $('month').hidden = !show; $('strip').hidden = show; $('month-btn').setAttribute('aria-expanded', String(show)); };
document.addEventListener('keydown', e => { if (e.key === 'n' && !e.metaKey && !e.ctrlKey && !e.altKey && !document.querySelector('dialog[open]') && !e.target.closest('input, textarea')) { e.preventDefault(); compose(); } });
apply(JSON.parse($('state').textContent));
// A platform just sent the user back here.
for (const [name, id] of [['linkedin', 'li'], ['linkedinPage', 'lp'], ['threads', 'th'], ['x', 'x']]) {
  const result = new URLSearchParams(location.search).get(name);
  if (!Object.hasOwn(LOGIN, result ?? '')) continue;
  history.replaceState(null, '', '/');
  settings();
  if (result === 'choose') choosePage();
  else toast(LOGIN[result](id), null, null, 12);
}
// Shows posts going out while the page is open.
setInterval(() => { if (!document.hidden && !dragged) api('GET', '/state').then(r => apply(r.state), () => {}); }, 5000);
