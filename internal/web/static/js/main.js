'use strict';
// Starts the page. Loaded last.

for (const el of document.querySelectorAll('[data-icon]')) el.replaceChildren(icon(el.dataset.icon), h('span', {}, el.textContent));
paint(); // the switch in the menu is on the page now
// The menu can be folded to its icons, and stays that way.
function fold(on) {
  document.body.classList.toggle('folded', on);
  $('fold').querySelector('span').textContent = on ? 'Show menu' : 'Hide menu';
  for (const el of $('nav').querySelectorAll('[data-icon]')) el.title = on ? el.textContent : '';
}
$('fold').onclick = () => { const on = !document.body.classList.contains('folded'); fold(on); try { localStorage.setItem('folded', on ? '1' : ''); } catch { /* storage can be blocked */ } };
try { fold(localStorage.getItem('folded') === '1'); } catch { fold(false); }
$('write').onclick = () => compose();
document.addEventListener('keydown', e => { if (e.key === 'n' && !e.metaKey && !e.ctrlKey && !e.altKey && !document.querySelector('dialog[open]') && !e.target.closest('input, textarea, select')) { e.preventDefault(); compose(); } });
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
