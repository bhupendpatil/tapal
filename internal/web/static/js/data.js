'use strict';
// What the page knows, talking to the server, and the message bar.

let posts = [], ideas = new Map(), files = new Map(), snippets = [], watched = 0, xCosts = { spent: 0, cap: 0 }, alerts = false, remind = {}, aiOn = false, seen = ''; // watched: sent just now, to say when it is out
function apply({ live: real, zone: home, accounts, media, ideas: names, posts: list, snippets: texts, x, alerts: canTell, remind: told, ai }) {
  const text = JSON.stringify([key(now()), real, home, accounts, media, names, list, texts, x, canTell, told, ai, list.filter(p => Date.parse(p.date) - Date.now() > 6e4).length]); // the day, so "Today" is right after midnight, and what is still ahead
  if (text === seen) return;
  seen = text;
  live = real;
  xCosts = x;
  snippets = texts;
  alerts = canTell;
  remind = told;
  aiOn = ai;
  $('practice').hidden = live;
  zone = home || hereZone();
  zoneKnown = !!home;
  for (const a of accounts) if (ACC[a.id]) { ACC[a.id].who = a.name; ACC[a.id].usual = a.usual; ACC[a.id].expires = a.expires; ACC[a.id].hand = a.hand; ACC[a.id].measured = a.measured; ACC[a.id].measureError = a.measureError; }
  files = new Map(media.map(m => [m.id, m]));
  ideas = new Map(names.map(i => [i.id, i]));
  const found = ids => ids.map(id => files.get(id)).filter(Boolean);
  posts = list.map(p => ({ ...p, date: new Date(p.date), media: found(p.media), more: p.more.map(x => ({ ...x, media: found(x.media) })) }));
  for (const p of posts) for (const t of Object.values(p.targets)) if (t.sent) t.sent = { ...t.sent, at: new Date(t.sent.at), media: found(t.sent.media), more: (t.sent.more || []).map(x => ({ ...x, media: found(x.media) })) };
  render();
  const q = posts.find(p => p.id === watched);
  if (q && q.status !== 'published') {
    if (['scheduled', 'publishing'].includes(q.status)) return;
    watched = 0;
    const free = !document.querySelector('dialog[open]'); // else the button would take someone away from what they are writing
    if (q.status === 'failed') toast(`This did not go out on ${which(q, 'failed')}.`, free && 'See why', () => open(q), 12);
    else if (q.status === 'unknown' && !handed(q)) toast('Tapal is not sure that this went out.', free && 'Check it', () => check(q), 12);
  } else if (q) {
    watched = 0;
    const url = Object.values(q.targets).find(t => t.url)?.url;
    toast(`Posted on ${which(q, 'published')}.${live ? '' : ' This was practice, so nobody sees it.'}`, live && url && 'See it', () => window.open(url, '_blank', 'noopener'));
  }
}
let changes = 0; // counts what this page asked the server to change
async function api(method, path, body) {
  let r;
  changes++;
  try { r = await fetch(path, { method, body: body && !(body instanceof Blob) ? JSON.stringify(body) : body }); } catch { throw new Error('Tapal is not answering. Check that it is running.'); }
  if (r.status === 401) {
    if ($('composer').open && dirty) throw new Error('You are logged out. Log in again in another tab, then save here.');
    location = '/login';
  }
  if (!r.ok) throw new Error((await r.text()).trim());
  changes++;
  return r.json();
}
const sent = (p, id) => p.targets?.[id]?.status === 'published';
const outAt = (p, id) => p.targets[id].sent?.at || p.date; // with the scheduler of X, this can be ahead
// Whether something of this post still goes out by itself, also when another place already failed.
const waits = p => p.status !== 'draft' && p.acc.some(id => p.targets[id].status === 'scheduled');
// How many parts of a chain are out, while the rest is not.
const partsOut = (p, id) => p?.targets?.[id]?.sent && !sent(p, id) ? 1 + p.targets[id].sent.more.length : 0;
const begun = p => p?.acc.find(id => partsOut(p, id));
const bare = more => (more || []).map(x => ({ text: x.text, media: x.media.map(m => m.id) }));
async function save(p, { draft = false, now = false } = {}) {
  const acc = p.acc.filter(id => !sent(p, id));
  const r = await api('POST', '/posts', { id: p.id || 0, date: p.date, text: p.text, acc, per: Object.fromEntries(Object.entries(p.per).filter(([id]) => acc.includes(id))), media: p.media.map(m => m.id), more: bare(p.more), alt: p.alt || {}, comment: p.comment || '', idea: p.idea || 0, options: p.options || {}, revision: p.revision || 0, draft, now });
  apply(r.state);
  return posts.find(q => q.id === r.id);
}
const tell = e => toast(e.message);
let page = 'week', week = 0, picked = now(), month = now(), lastAcc = ['fb', 'ig'], dragged = null;
const on = d => posts.filter(p => same(p.date, d)).sort((a, b) => a.date - b.date);

/* Toast */
let toastTimer, toastSec = 6;
const bar = $('toast');
const frontmost = () => [...document.querySelectorAll('dialog[open]')].at(-1) || document.body; // the sheet can be open over the composer
function toast(msg, label, run, sec = label ? 12 : 6) {
  const had = bar.contains(document.activeElement);
  if (bar.parentNode !== frontmost()) frontmost().append(bar);
  bar.replaceChildren(h('div', {}, msg, label && pill(label, () => { bar.replaceChildren(); run(); })));
  if (had) leaveToast();
  toastSec = sec;
  waitToast();
}
// For what cannot wait: its button is the next thing the keyboard presses.
let toastFrom;
function urgent(...args) {
  toast(...args);
  setTimeout(() => { toastFrom = document.activeElement; bar.querySelector('button')?.focus({ preventScroll: true }); }); // after a closing window has put the focus back
}
const leaveToast = () => (bar.querySelector('button') || (toastFrom?.isConnected ? toastFrom : $('write'))).focus({ preventScroll: true });
// It never goes away under someone's hand.
function waitToast() {
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    if (bar.matches(':hover, :has(:focus-visible)')) return waitToast();
    const had = bar.contains(document.activeElement);
    bar.replaceChildren();
    if (had) leaveToast();
  }, toastSec * 1000);
}
for (const d of document.querySelectorAll('dialog')) d.addEventListener('close', () => { if (bar.parentNode !== frontmost()) frontmost().append(bar); });
