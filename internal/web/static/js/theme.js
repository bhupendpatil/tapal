'use strict';
// Light or dark. Follows the computer until the switch says otherwise. Loaded in the head, so no page flashes in the wrong colours.
const night = matchMedia('(prefers-color-scheme: dark)');
let theme = null;
try { theme = localStorage.getItem('theme'); } catch { /* storage can be blocked */ }
const isDark = () => theme ? theme === 'dark' : night.matches;
function paint() {
  document.documentElement.style.colorScheme = theme ? (isDark() ? 'dark' : 'light') : '';
  for (const m of document.querySelectorAll('meta[name=theme-color]')) m.media = theme ? (m.dataset.for === 'dark') === isDark() ? 'all' : 'not all' : `(prefers-color-scheme: ${m.dataset.for})`;
  for (const b of document.querySelectorAll('.theme')) b.setAttribute('aria-checked', String(isDark()));
}
function setDark(on) {
  theme = on === night.matches ? null : on ? 'dark' : 'light'; // the same as the computer: follow it again
  try { theme ? localStorage.setItem('theme', theme) : localStorage.removeItem('theme'); } catch { /* storage can be blocked */ }
  paint();
}
document.addEventListener('click', e => { if (e.target.closest('.theme')) setDark(!isDark()); });
night.addEventListener('change', paint);
paint();
