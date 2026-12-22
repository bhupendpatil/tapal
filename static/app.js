'use strict';
if (document.body.classList.contains('login')) {
  const why = document.getElementById(location.search.slice(1));
  if (why?.classList.contains('issue')) { why.style.display = 'block'; why.setAttribute('role', 'alert'); }
} else {
const ACC = {
  fb: { mark: 'f', name: 'Facebook', who: 'Fern & Kiln', limit: 63206 },
  ig: { mark: 'ig', name: 'Instagram', who: '@fernandkiln', limit: 2200 },
  th: { mark: '@', name: 'Threads', who: '@fernandkiln', limit: 500 },
  x: { mark: 'X', name: 'X', who: '@fernandkiln', limit: 280 },
  li: { mark: 'in', name: 'LinkedIn me', who: 'Maya Rao', limit: 3000 },
  lp: { mark: 'co', name: 'LinkedIn Page', who: 'Fern & Kiln Studio', limit: 3000 },
};
const linked = id => id === 'li' || id === 'lp';
const $ = id => document.getElementById(id);

// Strings become text nodes, so user text can never turn into markup.
function h(tag, props = {}, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (v !== false && v != null) el.setAttribute(k, v === true ? '' : v);
  }
  el.append(...kids.flat(2).filter(k => k != null && k !== false));
  return el;
}
const pill = (label, onclick, cls = '') => h('button', { type: 'button', class: 'pill ' + cls, onclick }, label);
const link = (label, onclick) => h('button', { type: 'button', class: 'link', onclick }, label);

/* Dates */
const now = () => new Date();
const plus = (d, n) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n, d.getHours(), d.getMinutes());
const at = (n, hr, m = 0) => { const d = plus(now(), n); d.setHours(hr, m, 0, 0); return d; };
const key = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, 0)}-${String(d.getDate()).padStart(2, 0)}`;
const same = (a, b) => key(a) === key(b);
const clock = d => d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
const hm = d => `${String(d.getHours()).padStart(2, 0)}:${String(d.getMinutes()).padStart(2, 0)}`;
const fmt = (d, o) => d.toLocaleDateString('en-GB', o);
const dayName = d => same(d, now()) ? 'Today' : same(d, at(1, 0)) ? 'Tomorrow' : same(d, at(-1, 0)) ? 'Yesterday' : fmt(d, { weekday: 'long', day: 'numeric', month: 'long' });
const when = d => `${dayName(d)}, ${clock(d)}`;
const setDay = (d, day) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), d.getHours(), d.getMinutes());
const soon = () => { const d = new Date(Date.now() + 36e5); d.setMinutes(d.getMinutes() < 30 ? 30 : 60, 0, 0); return d; };
// What a clock on the wall in that zone shows, as if it were UTC.
const wall = (t, zone) => Date.parse(new Date(t).toLocaleString('sv-SE', { timeZone: zone }).replace(' ', 'T') + 'Z');
// The moment when a clock in that zone shows this time on this day. Twice, for days when the clocks change.
function zoned(day, time, zone) {
  const want = Date.parse(`${day}T${time}Z`), guess = want - (wall(want, zone) - want);
  return new Date(want - (wall(guess, zone) - guess));
}
const hereZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;
let zone = hereZone();
const awayOn = d => wall(d.getTime(), zone) !== wall(d.getTime(), hereZone()) && d;
const usualOn = (id, day) => ACC[id].usual ? zoned(day, ACC[id].usual, zone) : null;
const nextUsual = () => [0, 1].flatMap(n => lastAcc.map(id => usualOn(id, key(at(n, 0))))).find(d => d > now());
function slot(day) {
  const usual = lastAcc.map(id => usualOn(id, key(day))).find(Boolean), d = usual || setDay(at(0, 9), day);
  return d < now() && same(day, now()) ? soon() : d;
}

/* Server */
let posts = [], ideas = new Map(), files = new Map(), seen = '';
function apply({ zone: home, accounts, media, ideas: names, posts: list }) {
  const text = JSON.stringify([key(now()), home, accounts, media, names, list]); // the day, so "Today" is right after midnight
  if (text === seen) return;
  seen = text;
  zone = home || hereZone();
  for (const a of accounts) if (ACC[a.id]) { ACC[a.id].who = a.name; ACC[a.id].usual = a.usual; }
  files = new Map(media.map(m => [m.id, m]));
  ideas = new Map(names.map(i => [i.id, i]));
  const real = ids => ids.map(id => files.get(id)).filter(Boolean);
  posts = list.map(p => ({ ...p, date: new Date(p.date), media: real(p.media) }));
  for (const p of posts) for (const t of Object.values(p.targets)) if (t.sent) t.sent = { ...t.sent, at: new Date(t.sent.at), media: real(t.sent.media) };
  render();
}
async function api(method, path, body) {
  let r;
  try { r = await fetch(path, { method, body: body && !(body instanceof Blob) ? JSON.stringify(body) : body }); } catch { throw new Error('Tapal is not answering. Check that it is running.'); }
  if (r.status === 401) {
    if ($('composer').open && dirty) throw new Error('You are logged out. Log in again in another tab, then save here.');
    location = '/login';
  }
  if (!r.ok) throw new Error((await r.text()).trim());
  return r.json();
}
const sent = (p, id) => p.targets?.[id]?.status === 'published';
async function save(p, { draft = false, now = false } = {}) {
  const acc = p.acc.filter(id => !sent(p, id));
  const r = await api('POST', '/posts', { id: p.id || 0, date: p.date, text: p.text, acc, per: Object.fromEntries(Object.entries(p.per).filter(([id]) => acc.includes(id))), media: p.media.map(m => m.id), alt: p.alt || {}, comment: p.comment || '', idea: p.idea || 0, options: p.options || {}, revision: p.revision || 0, draft, now });
  apply(r.state);
  return posts.find(q => q.id === r.id);
}
const tell = e => toast(e.message);
let showEarlier = false, month = now(), lastAcc = ['fb', 'ig'], dragged = null;
const on = d => posts.filter(p => same(p.date, d)).sort((a, b) => a.date - b.date);

/* Toast */
let toastTimer;
const bar = $('toast');
function toast(msg, label, run, sec = 6) {
  (document.querySelector('dialog[open]') || document.body).append(bar);
  clearTimeout(toastTimer);
  bar.replaceChildren(h('div', {}, msg, label && pill(label, () => { bar.replaceChildren(); run(); })));
  toastTimer = setTimeout(() => bar.replaceChildren(), sec * 1000);
}
for (const d of document.querySelectorAll('dialog')) d.addEventListener('close', () => (document.querySelector('dialog[open]') || document.body).append(bar));

/* Home */
const canMove = p => ['scheduled', 'draft', 'missed', 'failed'].includes(p.status);
function dropOn(el, day) {
  el.addEventListener('dragover', e => { if (dragged) { e.preventDefault(); el.classList.add('over'); } });
  el.addEventListener('dragleave', e => { if (!el.contains(e.relatedTarget)) el.classList.remove('over'); });
  el.addEventListener('drop', e => { e.preventDefault(); el.classList.remove('over'); if (dragged?.whole) moveIdea(dragged.whole, dragged.date, day); else if (dragged) move(dragged, setDay(dragged.date, day)); dragged = null; });
  return el;
}
function dayButton(d, onclick, pressed) {
  const list = on(d), dots = [...new Set(list.flatMap(p => p.acc))].slice(0, 3);
  return h('button', { type: 'button', class: `day ${list.length ? 'busy' : ''} ${same(d, now()) ? 'today' : ''}`, 'aria-pressed': pressed == null ? null : String(pressed),
    'aria-label': `${dayName(d)}, ${list.length ? list.length + (list.length === 1 ? ' post' : ' posts') : 'free'}`, onclick },
    h('small', {}, same(d, now()) ? 'Today' : fmt(d, { weekday: 'short' })), String(d.getDate()),
    h('span', { class: 'dots' }, dots.length ? dots.map(p => h('i', { 'data-p': p })) : pressed == null && key(d) >= key(now()) ? '+' : ''));
}
function goDay(d) {
  if (!on(d).length) return key(d) < key(now()) ? toast('Nothing was posted that day.') : compose({ date: slot(d) });
  if (key(d) < key(now())) { showEarlier = true; render(); }
  const el = $('d' + key(d));
  el.scrollIntoView({ behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  el.querySelector('.open').focus({ preventScroll: true });
}
const badge = id => h('span', { class: 'badge', 'data-p': id, title: ACC[id].name }, h('span', { 'aria-label': ACC[id].name, role: 'img' }, ACC[id].mark));
const altOf = (p, m) => p.alt?.[m.id] || '';
function pic(m, alt = '') {
  if (m.kind === 'image') return h('img', { class: 'pic', loading: 'lazy', src: m.url, alt, draggable: 'false' });
  if (m.kind === 'video') return h('video', { class: 'pic', src: m.url, muted: true, playsinline: true, preload: 'metadata' });
  return h('div', { class: 'pic pdf' }, h('b', {}, 'PDF'), h('small', {}, m.name));
}

/* Previews. Close to the real thing, using our own simple icons. */
const ICON = {
  heart: 'M12 20s-7.5-4.6-7.5-10.2A4.1 4.1 0 0 1 12 7.300a4.100 4.100 0 0 1 7.500 2.500C19.500 15.400 12 20 12 20z',
  thumb: 'M7 11v9H4v-9zm0 0 4-8c2 0 3 1.300 2.600 3L13 9h6l-1.600 11H7',
  talk: 'M4 5h16v11H10l-5 4v-4H4z',
  again: 'm4 9 3-3 3 3M7 6v9a3 3 0 0 0 3 3h3m7-3-3 3-3-3m3 3V9a3 3 0 0 0-3-3h-3',
  send: 'M4 11 20 4l-6 16-3-7z',
};
function icon(name) {
  const ns = 'http://www.w3.org/2000/svg', svg = document.createElementNS(ns, 'svg'), path = document.createElementNS(ns, 'path');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('class', 'icon');
  path.setAttribute('d', ICON[name]);
  svg.append(path);
  return svg;
}
const row = (...items) => h('div', { class: 'acts', 'aria-hidden': 'true' }, items.map(([i, label]) => h('span', {}, icon(i), label)));
const KIND = { reel: 'Reel', story: 'Story' };
const kindOf = (id, o) => (id === 'fb' || id === 'ig') && KIND[o?.kind] || '';
// The photos LinkedIn can show as a carousel. carousel.go decides the same way.
const slides = list => list.length > 1 && list.every(m => m.kind === 'image' && !/\.gif$/.test(m.url));
const swipes = (id, o, list) => linked(id) && !!o?.carousel && slides(list);
function shots(id, list, alt, options) {
  if (!list.length) return id === 'ig' && h('div', { class: 'shots blank' }, 'Your photo or video goes here');
  const slide = ['ig', 'th'].includes(id) && list.length > 1 || swipes(id, options, list), shown = slide ? list : list.slice(0, 4);
  return h('div', { class: `shots ${slide ? 'slide' : 'n' + shown.length}`, tabindex: slide ? '0' : null, role: 'group', 'aria-label': `${list.length} attached` },
    shown.map((m, i) => h('div', {}, m.kind === 'video' ? h('video', { src: m.url, controls: true, playsinline: true, preload: 'metadata' }) : m.kind === 'pdf' ? h('iframe', { src: m.url + '#toolbar=0&navpanes=0&view=FitH', title: m.name }) : pic(m, altOf({ alt }, m)), !slide && i === 3 && list.length > 4 && h('b', { class: 'plus' }, `+${list.length - 4}`))));
}
// How much of a text that is too long still fits.
function fitting(id, text) {
  const c = [...text];
  let lo = 0, hi = c.length;
  while (lo < hi) { const m = (lo + hi + 1) >> 1; if (size(id, c.slice(0, m).join('')) > ACC[id].limit) hi = m - 1; else lo = m; }
  return c.slice(0, lo).join('').length;
}
function postView(id, text, list, date, alt, comment, options) {
  const kind = kindOf(id, options);
  const a = ACC[id], over = size(id, text) > a.limit, fits = over ? fitting(id, text) : text.length;
  const face = h('span', { class: 'face', 'aria-hidden': 'true' }, a.who.replace('@', '')[0]?.toUpperCase());
  const words = h('p', { class: text ? 'say' : 'say none' }, text ? [text.slice(0, fits), over && h('mark', {}, text.slice(fits))] : 'Your words appear here.');
  const time = fmt(date, { day: 'numeric', month: 'short' }), media = shots(id, list, alt, options);
  if (kind === 'Story') return h('article', { class: 'pv pv-story', 'data-p': id, 'aria-label': `${a.name} Story preview` }, h('header', {}, face, h('strong', {}, a.who), h('small', {}, 'Story')), media || h('div', { class: 'shots blank' }, 'Your photo or video goes here'), h('p', { class: 'say', hidden: true }));
  const topic = id === 'th' && options?.topic ? ` › ${options.topic}` : '', title = (linked(id) && list[0]?.kind === 'pdf' || swipes(id, options, list)) && options?.title;
  const reply = h('div', { class: 'reply', hidden: !comment }, face.cloneNode(true), h('p', {}, h('strong', {}, a.who), comment));
  const head = sub => h('header', {}, face, h('div', {}, h('strong', {}, a.who), (sub || kind) && h('small', {}, [kind, sub].filter(Boolean).join(' · '))));
  const body = {
    fb: () => [head(`${time} · Public`), words, media, row(['thumb', 'Like'], ['talk', 'Comment'], ['send', 'Share'])],
    ig: () => [head(), media, row(['heart'], ['talk'], ['send']), h('div', { class: 'cap' }, h('strong', {}, a.who.replace('@', '')), ' ', words), h('small', { class: 'cap' }, time)],
    th: () => [face, h('div', { class: 'side' }, h('div', {}, h('strong', {}, a.who.replace('@', '')), h('small', {}, topic + ' ' + time)), words, media, row(['heart'], ['talk'], ['again'], ['send']))],
    x: () => [face, h('div', { class: 'side' }, h('div', {}, h('strong', {}, a.who.replace('@', '')), h('small', {}, ` ${a.who} · ${time}`)), words, media, row(['talk'], ['again'], ['heart'], ['send']))],
    li: () => [head(`${time} · Anyone`), words, media, title && h('p', { class: 'doc' }, title), row(['thumb', 'Like'], ['talk', 'Comment'], ['again', 'Repost'], ['send', 'Send'])],
  }[id === 'lp' ? 'li' : id]();
  return h('article', { class: 'pv pv-' + (id === 'lp' ? 'li' : id), 'data-p': id, 'aria-label': `${a.name} preview` }, body, reply);
}
const tabs = (ids, now, pick, bad = () => false) => ids.length > 1 && h('div', { class: 'tabs', role: 'group', 'aria-label': 'Preview for' }, ids.map(id =>
  h('button', { type: 'button', 'data-p': id, 'data-tab': id, 'aria-pressed': String(id === now), 'aria-label': ACC[id].name + (bad(id) ? ', needs a fix' : ''), onclick: () => pick(id) }, h('span', { class: 'badge' }, ACC[id].mark), id === now && ACC[id].name, bad(id) && h('b', {}, '!'))));
// A preview that is only for looking at, for posts that can no longer be changed.
function shown(p) {
  const box = h('div', { class: 'shown' });
  const view = id => { const s = p.targets[id].sent; return s ? postView(id, s.text, s.media, s.at, s.alt, s.comment, s.options) : postView(id, p.per[id] ?? p.text, p.media, p.date, p.alt, p.comment, p.options); };
  const draw = id => { box.replaceChildren(...[tabs(p.acc, id, x => { draw(x); box.querySelector(`[data-tab=${x}]`).focus(); }), view(id)].filter(Boolean)); };
  draw(p.acc[0]);
  return box;
}
const TAG = { draft: 'Draft', publishing: 'Sending', published: 'Posted', missed: 'Missed', failed: 'Failed', unknown: 'Check this' };
const BAD = ['missed', 'failed', 'unknown'];
const which = (p, status) => new Intl.ListFormat('en').format(p.acc.filter(id => p.targets[id].status === status).map(id => ACC[id].name));
function card(p) {
  const el = h('article', { class: 'card', draggable: String(canMove(p)),
    ondragstart: e => { dragged = p; e.dataTransfer.setData('text/plain', p.text); el.classList.add('dragging'); },
    ondragend: () => { dragged = null; el.classList.remove('dragging'); } },
    p.media[0] && pic(p.media[0]),
    h('a', { href: '#post-' + p.id, class: 'open', draggable: String(canMove(p)), 'data-id': p.id, onclick: e => { e.preventDefault(); open(p); } },
      h('span', { class: 'meta' }, h('time', {}, clock(p.date)), h('span', { class: 'badges' }, p.acc.map(badge)), TAG[p.status] && h('span', { class: 'tag ' + (BAD.includes(p.status) ? 'bad' : '') }, TAG[p.status]), badComments(p).length > 0 && h('span', { class: 'tag bad' }, 'Comment missing')),
      h('span', { class: 'words' }, p.text || (p.media[0]?.name ?? 'No text yet'))),
    h('button', { type: 'button', class: 'round more', 'aria-label': 'More for this post', onclick: () => menu(p) }, '⋯'));
  return el;
}
// Posts from one idea share one card on each day.
function cards(d) {
  const list = on(d), mine = i => list.filter(p => p.idea === i), done = new Set();
  return list.map(p => {
    if (!p.idea || mine(p.idea).length < 2) return card(p);
    if (done.has(p.idea)) return null;
    done.add(p.idea);
    return ideaCard(ideas.get(p.idea), mine(p.idea));
  });
}
const tagOf = p => TAG[p.status] && h('span', { class: 'tag ' + (BAD.includes(p.status) ? 'bad' : '') }, TAG[p.status]);
const kindFor = p => p.acc.map(id => kindOf(id, p.options)).find(Boolean);
function ideaCard(idea, list) {
  const cover = list.find(p => p.media[0]?.kind === 'image')?.media[0] || files.get(list.find(p => p.options.cover)?.options.cover) || list.find(p => p.media[0])?.media[0];
  const worst = list.find(p => BAD.includes(p.status)) || (list.every(p => p.status === list[0].status) && list[0]);
  const free = list.some(movable), el = h('article', { class: 'card', draggable: String(free),
    ondragstart: e => { dragged = { whole: idea.id, date: list[0].date }; e.dataTransfer.setData('text/plain', idea.name); el.classList.add('dragging'); },
    ondragend: () => { dragged = null; el.classList.remove('dragging'); } }, cover && pic(cover),
    h('a', { href: '#idea-' + idea.id, class: 'open', draggable: String(free), 'data-idea': idea.id, onclick: e => { e.preventDefault(); ideaSheet(idea.id); } },
      h('span', { class: 'words' }, h('strong', {}, idea.name)),
      h('span', { class: 'meta' }, h('time', {}, [...new Set([list[0], list.at(-1)].map(p => clock(p.date)))].join(' to ')), h('span', { class: 'badges' }, [...new Set(list.flatMap(p => p.acc))].map(badge)), worst && tagOf(worst))));
  return el;
}
const ofIdea = id => posts.filter(p => p.idea === id).sort((a, b) => a.date - b.date);
const movable = p => ['draft', 'scheduled', 'missed'].includes(p.status);
const shift = (d, from, to) => plus(d, Math.round((setDay(from, to) - from) / 864e5));
// Every post keeps its time of day, and its distance in days from the others.
async function moveIdea(id, from, to) {
  const list = ofIdea(id).filter(movable), back = list.every(p => p.status === 'draft' || p.status === 'scheduled' && p.date > now());
  const send = dates => api('POST', `/ideas/${id}/move`, { dates });
  try {
    apply((await send(Object.fromEntries(list.map(p => [p.id, shift(p.date, from, to)])))).state);
    if ($('sheet').open) $('sheet').close();
    const near = posts.find(p => p.id === list[0].id);
    if (key(near.date) < key(now())) { showEarlier = true; render(); }
    focusPost(near);
    toast(`Moved ${list.length} ${list.length === 1 ? 'post' : 'posts'}.`, back && 'Undo', () => send(Object.fromEntries(list.map(p => [p.id, p.date]))).then(r => apply(r.state), tell));
  } catch (e) { tell(e); }
}
async function copyIdea(id, from, to) {
  const { name, notes } = ideas.get(id), list = ofIdea(id);
  try {
    const r = await api('POST', '/ideas', { name, notes, posts: list.map(p => ({ date: shift(p.date, from, to), text: p.text, acc: p.acc, per: p.per, media: p.media.map(m => m.id), alt: p.alt, comment: p.comment, options: p.options })) });
    apply(r.state);
    ideaSheet(r.id);
    toast(`Copied ${list.length} ${list.length === 1 ? 'post' : 'posts'} as drafts.`);
  } catch (e) { tell(e); }
}
function editIdea(id) {
  const idea = ideas.get(id);
  const name = h('input', { value: idea.name, maxlength: 200, required: true }), notes = h('textarea', { id: 'i-notes', placeholder: 'Reply to comments in the first hour' });
  notes.value = idea.notes;
  sheet('Edit this idea', h('form', { onsubmit: async e => {
    e.preventDefault();
    try { apply((await api('POST', `/ideas/${id}`, { name: name.value, notes: notes.value })).state); ideaSheet(id); toast('Idea saved.'); } catch (e) { tell(e); }
  } }, h('label', { class: 'field' }, 'Name', name), h('label', { class: 'field' }, 'Before posting', notes), h('p', {}, 'Only you see these. They are never posted.'),
  h('button', { class: 'pill primary' }, 'Save')), pill('Back', () => ideaSheet(id)));
  name.focus();
}
function ideaDay(id, copying) {
  const list = ofIdea(id).filter(p => copying || movable(p)), from = list[0].date, stay = ofIdea(id).length - list.length;
  let to = from < now() ? at(0, 0) : from;
  const box = h('div', { class: 'days' }), date = h('input', { type: 'date', min: key(now()), max: '2099-12-31', 'aria-label': 'Another date', onblur: () => { date.value = key(to); }, onchange: () => { const d = new Date(date.value + 'T00:00'); if (d.getFullYear() > 1999) { to = d; draw(); } } });
  const draw = () => { box.replaceChildren(...Array.from({ length: 14 }, (_, i) => dayButton(at(i, 0), () => { to = at(i, 0); draw(); box.children[i].focus(); }, same(at(i, 0), to)))); if (document.activeElement !== date) date.value = key(to); };
  draw();
  sheet(copying ? 'Copy this idea' : 'Move this idea', h('p', {}, `Pick the day for the first post. ${list.length > 1 ? 'The others keep their distance, and every' : 'The'} post keeps its time.`),
    stay > 0 && h('p', {}, `${stay} ${stay === 1 ? 'post stays where it is, because it has' : 'posts stay where they are, because they have'} already gone out or ${stay === 1 ? 'needs' : 'need'} your attention.`),
    box, h('div', { class: 'time' }, 'or on', date), pill(copying ? 'Copy as drafts' : 'Move', () => (copying ? copyIdea : moveIdea)(id, from, to), 'primary'), cancel());
}
function ideaSheet(id) {
  const idea = ideas.get(id), list = ofIdea(id), drafts = list.filter(p => p.status === 'draft');
  sheet(idea.name,
    h('ul', { class: 'rows' }, list.map(p => h('li', {}, h('button', { type: 'button', 'aria-label': `${p.acc.map(a => ACC[a].name).join(', ')}, ${when(p.date)}, ${TAG[p.status] || 'Scheduled'}`, onclick: closing(() => open(p)) },
      h('span', { class: 'badges' }, p.acc.map(badge)), h('span', {}, h('b', {}, when(p.date)), h('small', {}, [kindFor(p), p.text || p.media[0]?.name].filter(Boolean).join(' · '))),
      p.status === 'draft' && p.date < now() ? h('span', { class: 'tag bad' }, 'Past') : tagOf(p)), h('button', { type: 'button', class: 'round more', 'aria-label': `More for ${p.acc.map(a => ACC[a].name).join(', ')}, ${when(p.date)}`, onclick: () => menu(p) }, '⋯')))),
    idea.notes && h('details', { open: drafts.length > 0 }, h('summary', {}, 'Before posting'), h('p', { class: 'notes' }, idea.notes)),
    drafts.length > 0 && pill(drafts.length > 1 ? `Schedule all ${drafts.length} drafts` : 'Schedule the draft', () => scheduleAll(id), 'primary'),
    pill('Edit name and notes', () => editIdea(id)), list.some(movable) && pill('Move to another day', () => ideaDay(id)), pill('Copy to another day', () => ideaDay(id, true)), cancel());
}
// Checks each draft as the composer would. Whatever is not ready stays a draft, with the reason.
async function scheduleAll(id) {
  if (busy) return;
  busy = true;
  const left = [];
  let n = 0;
  try {
    for (const p of ofIdea(id).filter(p => p.status === 'draft')) {
      const bad = p.acc.length ? p.acc.map(a => issue(a, p, true)).find(Boolean)?.[0] : 'No place to post is picked.';
      const why = p.date < now() ? 'Its time has already passed.' : bad;
      try { if (why) throw new Error(why); await save(p); n++; } catch (e) { left.push([p, e.message]); }
    }
  } finally { busy = false; }
  if (!left.length) { $('sheet').close(); return toast(`Scheduled ${n} ${n === 1 ? 'post' : 'posts'}.`); }
  sheet(n ? `Scheduled ${n}. ${left.length} still to fix` : 'Nothing was scheduled',
    left.map(([p, why]) => h('div', { class: 'todo' }, h('strong', {}, `${p.acc.map(a => ACC[a].name).join(', ') || 'No place'}, ${when(p.date)}`), h('p', {}, why), pill('Fix it', closing(() => compose(p, p))))), cancel());
}
const group = d => dropOn(h('section', { class: 'group', id: 'd' + key(d) }, h('h2', {}, dayName(d)), cards(d)), d);
const badComments = p => p.acc.filter(id => ['failed', 'unknown'].includes(p.targets[id].comment));
function todo() {
  return [...posts.filter(p => BAD.includes(p.status)).map(p => {
    const why = Object.values(p.targets).find(t => t.status === p.status).error;
    if (p.status === 'unknown') return [`This may already be on ${which(p, 'unknown')}`, p.text, 'Check it', () => check(p)];
    if (p.status === 'failed') return [`This did not go out on ${which(p, 'failed')}`, `${p.text} ${why}`, 'Fix it', closing(() => compose(p, p))];
    return ['This post was missed', `${p.text} ${why}`, 'Pick a new time', () => mover(p)];
  }), ...posts.flatMap(p => badComments(p).map(id => [p.targets[id].comment === 'unknown' ? `The first comment may be missing on ${ACC[id].name}` : `The first comment is missing on ${ACC[id].name}`, `${p.comment} ${p.targets[id].commentError}`, 'Sort it out', () => checkComment(p, id)]))];
}
// Drawing again must not lose the place of someone who uses the keyboard.
function render() {
  const el = document.activeElement, box = el?.closest('.card, #strip'), n = box && [...box.querySelectorAll('a, button')].indexOf(el);
  const post = box?.querySelector('.open')?.dataset, day = box?.closest('.group')?.id;
  drawHome();
  if (!box || el.isConnected) return;
  const again = box.id ? $('strip') : (document.querySelector(post.id ? `.card:has([data-id="${post.id}"])` : `#${day} .card:has([data-idea="${post.idea}"])`));
  again?.querySelectorAll('a, button')[n]?.focus({ preventScroll: true });
}
function drawHome() {
  const n = todo().length;
  $('fix').hidden = !n;
  $('fix').textContent = `${n} to fix`;
  const scroll = $('strip').firstChild?.scrollLeft || 0;
  $('strip').replaceChildren(h('div', { class: 'days' }, Array.from({ length: 14 }, (_, i) => dropOn(dayButton(at(i, 0), () => goDay(at(i, 0))), at(i, 0)))));
  $('strip').firstChild.scrollLeft = scroll;
  const days = [...new Map(posts.map(p => [key(p.date), p.date])).entries()].sort().map(e => e[1]);
  const past = days.filter(d => key(d) < key(now())), next = days.filter(d => key(d) >= key(now()));
  $('feed').replaceChildren(...[
    past.length && h('button', { type: 'button', class: 'link earlier', 'aria-expanded': String(showEarlier), onclick: () => { showEarlier = !showEarlier; render(); document.querySelector('.earlier').focus(); } }, showEarlier ? 'Hide earlier posts' : 'Show earlier posts'),
    ...(showEarlier ? past.map(group) : []), ...next.map(group),
    !next.length && h('p', { class: 'group' }, 'Nothing planned yet. Tap a day above to fill it. ', !posts.length && h('a', { class: 'link', href: '/guide' }, 'New here? Read the guide'))].filter(Boolean));
  drawMonth();
}
function drawMonth() {
  const first = new Date(month.getFullYear(), month.getMonth(), 1), start = plus(first, -((first.getDay() + 6) % 7));
  const go = n => { month = new Date(month.getFullYear(), month.getMonth() + n, 1); drawMonth(); $('month').querySelectorAll('.round')[n < 0 ? 0 : 1].focus(); };
  $('month').replaceChildren(h('header', {}, h('h2', {}, fmt(first, { month: 'long', year: 'numeric' })),
    h('button', { type: 'button', class: 'round', 'aria-label': 'Previous month', onclick: () => go(-1) }, '‹'), h('button', { type: 'button', class: 'round', 'aria-label': 'Next month', onclick: () => go(1) }, '›')),
    h('div', { class: 'grid' }, Array.from({ length: 42 }, (_, i) => plus(start, i)).filter((d, i) => i < 35 || plus(start, 35).getMonth() === first.getMonth()).map(d => { const b = dropOn(dayButton(d, () => goDay(d)), d); if (d.getMonth() !== first.getMonth()) b.classList.add('out'); return b; })));
}
const focusPost = p => (document.querySelector(`[data-id="${p.id}"]`) || document.querySelector(`#d${key(p.date)} [data-idea="${p.idea}"]`) || $('write')).focus();
async function move(p, date) {
  if (date < now()) return toast('That time has already passed. Pick a later one.', 'Pick a time', () => mover(p));
  const draft = p.status === 'draft', old = p.date, undo = draft || p.status === 'scheduled';
  try {
    const q = await save({ ...p, date }, { draft });
    focusPost(q);
    toast(`Moved to ${when(date)}.`, undo && 'Undo', () => save({ ...q, date: old }, { draft }).then(focusPost, tell));
  } catch (e) { tell(e); }
}

/* Sheets */
function sheet(title, ...kids) {
  const keep = $('sheet').contains(bar) && bar;
  $('sheet').replaceChildren(...[h('h2', { id: 'sheet-h', tabindex: '-1' }, title), ...kids.flat(), keep].filter(Boolean));
  $('sheet').setAttribute('aria-labelledby', 'sheet-h');
  if (!$('sheet').open) $('sheet').showModal();
  else $('sheet-h').focus(); // the button that led here is gone
}
const closing = f => () => { $('sheet').close(); f(); };
const cancel = () => pill('Close', () => $('sheet').close());
$('sheet').addEventListener('click', e => { if (e.target === $('sheet')) { const r = $('sheet').getBoundingClientRect(); if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) $('sheet').close(); } });
function menu(p) {
  sheet(when(p.date), h('p', { class: 'quote' }, p.text),
    p.idea > 0 && pill('Show the whole idea', () => ideaSheet(p.idea)),
    canMove(p) && pill('Move to another day', () => mover(p)), pill('Duplicate', closing(() => duplicate(p))),
    p.status !== 'publishing' && pill('Delete', () => remove(p)), cancel());
}
async function remove(p, sure) {
  const live = p.acc.some(id => sent(p, id) || p.targets[id].status === 'unknown');
  if (live && !sure) return sheet('Delete this from Tapal?', h('p', {}, 'Only Tapal forgets it. Anything already posted stays online.'), pill('Delete from Tapal', () => remove(p, true), 'primary'), cancel());
  $('sheet').close();
  try {
    apply((await api('DELETE', '/posts/' + p.id)).state);
    $('write').focus();
    toast('Deleted.', !live && 'Undo', () => save({ ...p, id: 0 }, { draft: p.status !== 'scheduled' || p.date < now() }).then(focusPost, tell));
  } catch (e) { tell(e); }
}
const duplicate = p => compose({ acc: [...p.acc], text: p.text, media: [...p.media], alt: { ...p.alt }, comment: p.comment, options: { ...p.options }, per: { ...p.per }, date: slot(at(1, 9)) });
function picker(get, set, days = 14) {
  const box = h('div', { class: 'days' }), time = h('input', { type: 'time', 'aria-label': 'Time', onchange: () => { const [a, b] = time.value.split(':'); if (b) { const d = new Date(get()); d.setHours(a, b); set(d); draw(); } } });
  const date = h('input', { type: 'date', min: key(now()), max: '2099-12-31', 'aria-label': 'Another date', onblur: () => { date.value = key(get()); }, onchange: () => { const d = new Date(date.value + 'T' + hm(get())); if (d.getFullYear() > 1999) { set(d); draw(); } } });
  const late = h('p', { class: 'issue late', role: 'status', hidden: true }, 'That time has already passed. Pick a later one.');
  // While someone types a date, it changes with every key. Writing it back would throw away what they typed.
  const draw = () => { late.hidden = get() >= now(); box.replaceChildren(...Array.from({ length: days }, (_, i) => dayButton(at(i, 0), () => { let d = setDay(get(), at(i, 0)); if (d < now()) d = soon(); set(d); draw(); box.children[i].focus(); }, same(at(i, 0), get())))); if (document.activeElement !== time) time.value = hm(get()); if (document.activeElement !== date) date.value = key(get()); };
  draw();
  return [box, h('div', { class: 'time' }, 'at', time, 'or on', date), late];
}
function mover(p) {
  let d = p.date < now() ? soon() : p.date;
  sheet('Move this post', h('p', { class: 'quote' }, p.text), picker(() => d, v => { d = v; }), pill('Move', closing(() => move(p, d)), 'primary'), cancel());
}
// Asked one place at a time: a post can be on one and missing on another.
function check(p) {
  const id = p.acc.find(a => p.targets[a].status === 'unknown'), where = ACC[id].name;
  const answer = posted => async () => {
    $('sheet').close();
    try {
      apply((await api('POST', `/posts/${p.id}/resolve`, { account: id, posted })).state);
      const q = posts.find(x => x.id === p.id);
      if (q.status === 'unknown') return check(q);
      if (q.status === 'failed') return compose(q, q);
      focusPost(q);
      toast('Marked as posted.');
    } catch (e) { tell(e); }
  };
  sheet(`Is this post on ${where}?`, shown({ ...p, acc: [id] }), h('p', {}, `Tapal sent it, but got no clear answer. Look on ${where} first, so it is not posted twice.`),
    p.targets[id].checking && h('p', {}, 'Tapal is looking too, so you can also wait a few minutes.'),
    pill('Yes, it is there', answer(true), 'primary'), pill('No, it is not there', answer(false)), cancel());
}
function checkComment(p, id) {
  const answer = there => async () => {
    $('sheet').close();
    try { apply((await api('POST', `/posts/${p.id}/comment`, { account: id, there })).state); focusPost(p); toast(there ? 'Marked as done.' : 'Adding the comment…'); } catch (e) { tell(e); }
  };
  const unsure = p.targets[id].comment === 'unknown';
  sheet(unsure ? `Is your comment on ${ACC[id].name}?` : 'The first comment is missing', shown({ ...p, acc: [id] }),
    h('p', {}, `Your post is on ${ACC[id].name}. ${p.targets[id].commentError}`), unsure && h('p', {}, 'Look there first, so it is not added twice.'),
    pill(unsure ? 'No, add it' : 'Try again', answer(false), 'primary'), pill(unsure ? 'Yes, it is there' : 'I added it myself', answer(true)), cancel());
}
function open(p) {
  if (p.status === 'published' && badComments(p).length) return checkComment(p, badComments(p)[0]);
  if (p.status === 'unknown') return check(p);
  if (p.status === 'publishing') return toast('This post is being sent right now.');
  if (p.status === 'published') return sheet('Posted', shown(p), h('p', {}, `Went out ${when(p.date)} on ${which(p, 'published')}.`), pill('Use it again', closing(() => duplicate(p)), 'primary'), cancel());
  compose(p, p);
}
$('fix').onclick = () => sheet('To fix', todo().map(([t, d, l, run]) => h('div', { class: 'todo' }, h('strong', {}, t), h('p', { class: 'quote' }, d), pill(l, run))), cancel());

/* Composer */
let w = null, orig = null, uploads = 0, busy = false, saveTimer, queue = Promise.resolve(), view = null, tried = false, finished = false, dirty = false, commenting = false;
const textOf = (id, v = w) => v.per[id] ?? v.text;
// Counts text the way each platform does. limits.go does the same and has the last word.
const LINK = /(?:https?:\/\/|\bwww\.)\S*[^\s.,!?;:)'"]|\b(?:[a-z0-9-]+\.)+(?:com|org|net|in|io|co|ai|me|shop|app|dev|info|biz|uk|us|eu)\b(?:\/\S*[^\s.,!?;:)'"])?/gi;
const E = '[\\u{1F000}-\\u{1FAFF}\\u2300-\\u23FF\\u2600-\\u27BF\\u2B00-\\u2BFF](?:\\uFE0F|[\\u{1F3FB}-\\u{1F3FF}])?';
const EMOJI = new RegExp(`[\\u{1F1E6}-\\u{1F1FF}]{2}|[0-9#*]\\uFE0F?\\u20E3|${E}[\\u{E0020}-\\u{E007F}]*(?:\\u200D${E})*|[\\u203C-\\u3299]\\uFE0F`, 'gu');
const links = t => t.match(LINK) || [], hasLink = t => links(t).length > 0;
function size(id, t) {
  if (id === 'li' || id === 'lp') return t.length;
  let n = 0;
  if (id === 'x') {
    t = t.replace(LINK, () => { n += 23; return ''; }).replace(EMOJI, () => { n += 2; return ''; });
    for (const c of t) { const u = c.codePointAt(0); n += u <= 0x10FF || u >= 0x2000 && u <= 0x200D || u >= 0x2010 && u <= 0x201F || u >= 0x2032 && u <= 0x2037 ? 1 : 2; }
    return n;
  }
  if (id === 'th') t = t.replace(EMOJI, e => { n += new TextEncoder().encode(e).length; return ''; });
  return n + [...t].length;
}
const FILES = { fb: 10, ig: 20, th: 20, x: 20, li: 20, lp: 20 };
function issue(id, v = w, strict = tried) {
  const kind = kindOf(id, v.options), t = kind === 'Story' ? '' : textOf(id, v), over = size(id, t) - ACC[id].limit, pdf = v.media.some(m => m.kind === 'pdf');
  const long = (id === 'x' || id === 'th') && size(id, v.comment || '') - ACC[id].limit;
  if (over > 0) return [`${over} characters too long for ${ACC[id].name}.`, v.acc.length > 1 && `Make a separate version for ${ACC[id].name}`, () => separate(id)];
  if (long > 0) return [`The first reply is ${long} characters too long for ${ACC[id].name}.`, 'Shorten it', () => { commenting = true; draw(); $('c-comment').focus(); }];
  if (kind && (v.media.length !== 1 || kind === 'Reel' && v.media[0].kind !== 'video' || pdf)) return [kind === 'Reel' ? 'A Reel needs one video, and nothing else.' : 'A Story needs one photo or one video.', 'Make it a normal post', () => { delete w.options.kind; changed(); }];
  if (pdf && !linked(id)) return ['PDFs only work on LinkedIn.', `Leave out ${ACC[id].name}`, () => toggle(id)];
  if (pdf && !v.options?.title?.trim()) return ['LinkedIn needs a title for the PDF.', 'Write one', () => $('c-title').focus()];
  if (swipes(id, v.options, v.media) && !v.options.title?.trim()) return ['LinkedIn needs a title for the carousel.', 'Write one', () => $('c-title').focus()];
  if (pdf && v.media.length > 1) return ['LinkedIn takes a PDF on its own.', 'Remove the PDF', () => { w.media = w.media.filter(m => m.kind !== 'pdf'); changed(); }];
  const has = f => v.media.some(f), name = linked(id) ? 'LinkedIn' : ACC[id].name, gif = m => /\.gif$/.test(m.url), video = m => m.kind === 'video';
  const no = has(gif) && !linked(id) && id !== 'x' ? `A GIF does not move on ${name}. Use a video or a picture.`
    : has(gif) && id === 'x' && v.media.length > 1 ? 'X takes a GIF on its own.'
    : has(video) && id !== 'ig' && id !== 'th' && v.media.length > 1 ? `${name} takes one video on its own.`
    : v.media.length > FILES[id] ? `${name} takes at most ${FILES[id]} files in one post.`
    : id === 'ig' && (t.match(/#[\p{L}\p{M}\p{N}_]+/gu) || []).length > 30 ? 'Instagram takes at most 30 hashtags.'
    : id === 'th' && new Set(links(t)).size > 5 ? 'Threads takes at most 5 links.'
    : id === 'th' && /[.&]/.test(v.options?.topic || '') ? 'A Threads topic cannot contain a full stop or &.' : '';
  if (no) return [no, `Leave out ${ACC[id].name}`, () => toggle(id)];
  if (id === 'ig' && !v.media.length && (t || strict)) return ['Instagram needs a photo or video.', 'Add one', () => $('c-file').click()];
  if (strict && !t.trim() && !v.media.length) return ['There is nothing to post yet.', 'Write something', () => $('c-text').focus()];
}
// Narrow windows show writing or preview, one at a time. Wide ones show both.
function mode(m) {
  $('composer').dataset.mode = m;
  for (const b of $('c-mode').children) b.setAttribute('aria-pressed', String(b.dataset.mode === m));
}
$('c-mode').onclick = e => { if (e.target.dataset.mode) { mode(e.target.dataset.mode); $('composer').scrollTop = 0; } };
function compose(from = {}, post = null) {
  orig = post;
  w = { id: post?.id, revision: post?.revision, acc: (from.acc || lastAcc).filter(id => !post || !sent(post, id)), text: from.text || '', per: { ...from.per }, media: [...(from.media || [])], alt: { ...from.alt }, comment: from.comment || '', idea: from.idea, options: { ...from.options }, date: from.date > now() ? from.date : !from.date && nextUsual() || soon() };
  if (w.acc.length === 1 && w.acc[0] in w.per) { w.text = w.per[w.acc[0]]; w.per = {}; }
  view = w.acc[0]; tried = finished = dirty = false; commenting = !!w.comment;
  $('c-saved').textContent = '';
  drawWhen();
  mode('write');
  draw();
  if (!$('composer').open) $('composer').showModal();
  $('composer').scrollTop = 0;
  $('c-text').focus();
}
const blank = v => !v.text.trim() && !v.comment.trim() && !v.media.length && !Object.values(v.per).some(Boolean);
const drafting = () => !orig || orig.status === 'draft';
function changed() {
  dirty = true;
  draw();
  $('c-saved').textContent = drafting() ? 'Saving…' : 'Changes not saved yet';
  clearTimeout(saveTimer);
  if (drafting()) saveTimer = setTimeout(autosave, 700);
}
// Saves run one after another, so a slow early save can never overwrite a later one.
function drawWhen() {
  $('c-when').replaceChildren(h('legend', {}, 'When'), ...picker(() => w.date, d => { w.date = d; changed(); }, 7), h('p', { id: 'c-usual' }));
}
// One tap to the usual time of each picked place, on the day that is picked.
function drawUsual() {
  const times = new Map();
  for (const id of w.acc) { const t = usualOn(id, key(w.date)); if (t && t > now() && hm(t) !== hm(w.date)) times.set(+t, [...(times.get(+t) || []), ACC[id].name]); }
  $('c-usual').replaceChildren(...[...times].map(([t, names]) => link(`Usual for ${new Intl.ListFormat('en').format(names)}: ${clock(new Date(t))}`, () => { w.date = new Date(t); drawWhen(); changed(); $('c-when').querySelector('input').focus(); })),
    ...(awayOn(w.date) ? [h('span', {}, `Shown in this computer's time zone. In ${place(zone)} it is ${w.date.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit', timeZone: zone })}.`)] : []));
}
// Browsers still use some old city names.
const CITY = { Calcutta: 'Kolkata', Katmandu: 'Kathmandu', Saigon: 'Ho Chi Minh City', Rangoon: 'Yangon', Kiev: 'Kyiv' };
const place = z => z.replace(/[^/]+$/, c => CITY[c] || c).replace(/_/g, ' ').replaceAll('/', ', ');
function settings() {
  const zones = [...new Set([zone, hereZone(), ...Intl.supportedValuesOf('timeZone')])].sort();
  const pick = h('select', { id: 's-zone' }, zones.map(z => h('option', { value: z, selected: z === zone }, place(z))));
  const times = Object.entries(ACC).map(([id, a]) => [id, h('input', { type: 'time', value: a.usual || '', 'aria-label': `Usual time for ${a.name}` })]);
  sheet('Settings',
    h('label', { class: 'field' }, 'Time zone', pick),
    awayOn(now()) && h('p', {}, `This computer is in ${place(hereZone())}. Usual times and imports follow the zone above. The calendar shows this computer's time.`),
    h('h3', {}, 'Usual posting times'), h('p', {}, 'New posts start at this time, and so do imported posts that have none. Leave one empty for 9:00.'),
    h('div', { class: 'usual' }, times.map(([id, el]) => h('label', {}, badge(id), h('span', {}, ACC[id].name), el))),
    pill('Save', async () => {
      if (times.some(([, el]) => el.validity.badInput)) return toast('Finish the time, or clear it.');
      try { apply((await api('POST', '/settings', { zone: pick.value, usual: Object.fromEntries(times.map(([id, el]) => [id, el.value])) })).state); $('sheet').close(); toast('Settings saved.'); } catch (e) { tell(e); }
    }, 'primary'), cancel());
}
$('settings').onclick = settings;
function autosave(mine = w) {
  clearTimeout(saveTimer);
  return queue = queue.then(async () => {
    let note = '', saved = !mine.done;
    if (!mine.done && (mine.id || !blank(mine))) {
      try { const p = await save(mine, { draft: true }); mine.id = p.id; mine.revision = p.revision; if (w === mine) orig = p; note = 'Draft saved'; } catch (e) { saved = false; note = 'Not saved. ' + e.message; }
    }
    if (w === mine) $('c-saved').textContent = note;
    return saved;
  });
}
// Gives one place its own copy of the post in the same idea, with its own time, files and text.
async function separate(id) {
  if (busy) return;
  if (uploads) return toast('Your file is still being added. Try again in a moment.');
  if (!drafting() && dirty) return toast('Save your changes first. Then make the separate version.');
  if (drafting() && blank(w)) return toast('Write something first. Then make the separate version.');
  busy = true;
  try {
    if (drafting() && !await autosave()) return toast('This draft could not be saved, so there is no separate version yet.');
    const first = orig.id, r = await api('POST', `/posts/${first}/split`, { account: id });
    apply(r.state);
    const own = posts.find(p => p.id === r.id);
    compose(own, own);
    toast(`${ACC[id].name} has its own version now.`, 'Open the other one', () => {
      const other = posts.find(p => p.id === first);
      if (!other) return;
      if (dirty && !drafting()) return toast('Save your changes first.');
      (dirty ? autosave() : queue).then(() => compose(other, other));
    }, 8);
  } catch (e) { tell(e); } finally { busy = false; }
}
/* The order of the files is the order of a carousel. */
let lifted = null;
function reorder(i, to) {
  w.media.splice(to, 0, ...w.media.splice(i, 1));
  changed();
}
const sortable = i => w.media.length < 2 ? {} : {
  draggable: 'true',
  ondragstart: e => { lifted = i; e.dataTransfer.setData('text/x-tapal', ''); e.dataTransfer.effectAllowed = 'move'; e.currentTarget.classList.add('dragging'); },
  ondragend: e => { lifted = null; e.currentTarget.classList.remove('dragging'); },
  ondragover: e => { if (lifted != null) { e.preventDefault(); e.currentTarget.classList.add('over'); } },
  ondragleave: e => { if (!e.currentTarget.contains(e.relatedTarget)) e.currentTarget.classList.remove('over'); },
  ondrop: e => { if (lifted == null) return; e.preventDefault(); const from = lifted; lifted = null; if (from !== i) reorder(from, i); else e.currentTarget.classList.remove('over'); },
};
function nudge(m, i, by) {
  return h('button', { type: 'button', disabled: !w.media[i + by], 'aria-label': `Move ${m.name} ${by < 0 ? 'earlier' : 'later'}, now ${i + 1} of ${w.media.length}`, onclick: () => {
    reorder(i, i + by);
    const [back, , on] = $('c-media').children[i + by].querySelector('.order').children, same = by < 0 ? back : on;
    (same.disabled ? by < 0 ? on : back : same).focus();
  } }, by < 0 ? '‹' : '›');
}
function toggle(id) {
  const adding = !w.acc.includes(id);
  w.acc = Object.keys(ACC).filter(a => a === id ? adding : w.acc.includes(a));
  view = adding ? id : w.acc.includes(view) ? view : w.acc[0];
  changed();
}
function draw() {
  const keep = document.activeElement?.dataset?.acc;
  $('c-acc').replaceChildren(...Object.entries(ACC).map(([id, a]) => { const bad = w.acc.includes(id) && issue(id), had = orig && sent(orig, id); return h('button', { type: 'button', class: 'acc', disabled: had, 'data-p': id, 'data-acc': id, 'aria-pressed': String(w.acc.includes(id)), 'aria-label': a.name + (had ? ', already posted' : bad ? ', needs a fix' : ''), onclick: () => toggle(id) }, h('span', {}, had ? '✓' : a.mark), had ? `${a.name}: posted` : a.name, bad && h('b', {}, '!')); }));
  if (keep) $('c-acc').querySelector(`[data-acc=${keep}]`)?.focus();
  const t = w.text;
  if ($('c-text').value !== t) $('c-text').value = t;
  const tight = w.acc.filter(a => !(a in w.per)).sort((a, b) => ACC[a].limit - size(a, t) - ACC[b].limit + size(b, t))[0];
  const left = tight && ACC[tight].limit - size(tight, t);
  $('c-count').textContent = !tight || left > 300 ? '' : left < 0 ? `${-left} too many for ${ACC[tight].name}` : `${left} left for ${ACC[tight].name}`;
  $('c-media').replaceChildren(...w.media.map((m, i) => h('li', sortable(i), pic(m), m.kind === 'image' && h('button', { type: 'button', class: 'alt', 'data-alt': m.id, 'aria-label': `${altOf(w, m) ? 'Edit' : 'Add'} alt text for ${m.name}`, onclick: () => describe(m) }, altOf(w, m) ? '✓ Alt text' : '+ Alt text'), h('button', { type: 'button', class: 'round', 'aria-label': `Remove ${m.name}`, onclick: () => { w.media.splice(i, 1); changed(); $('c-add').focus(); } }, '✕'), w.media.length > 1 && h('div', { class: 'order' }, nudge(m, i, -1), h('span', { 'aria-hidden': 'true' }, i + 1), nudge(m, i, 1)))));
  const can = w.acc.length > 0, replies = w.acc.every(id => id === 'th' || id === 'x');
  $('c-first').textContent = replies ? '+ First reply' : '+ First comment';
  $('c-comment-label').textContent = replies ? 'First reply' : 'First comment';
  $('c-first').hidden = !can || commenting;
  $('c-comment-box').hidden = !can || !commenting;
  if ($('c-comment').value !== w.comment) $('c-comment').value = w.comment;
  $('c-comment-on').textContent = new Intl.ListFormat('en').format(w.acc.map(id => ACC[id].name));
  drawOptions();
  drawUsual();
  $('c-go').textContent = orig && orig.status === 'scheduled' ? 'Save changes' : 'Schedule';
  look();
}
function drawOptions() {
  const o = w.options, meta = w.acc.some(id => id === 'fb' || id === 'ig'), video = w.media.some(m => m.kind === 'video'), cover = files.get(o.cover);
  $('c-kind-box').hidden = !meta;
  $('c-kind').value = o.kind || '';
  $('c-story').hidden = !w.acc.some(id => kindOf(id, o) === 'Story') || !w.text.trim();
  const swipe = w.acc.some(id => swipes(id, o, w.media));
  $('c-photos-box').hidden = !(w.acc.some(linked) && slides(w.media));
  $('c-photos').value = o.carousel ? '1' : '';
  $('c-title-label').textContent = swipe ? 'Carousel title' : 'PDF title';
  $('c-title-box').hidden = !(swipe || w.acc.some(linked) && w.media.some(m => m.kind === 'pdf'));
  $('c-topic-box').hidden = !w.acc.includes('th');
  for (const k of ['title', 'topic']) if ($('c-' + k).value !== (o[k] || '')) $('c-' + k).value = o[k] || '';
  $('c-cover-box').hidden = !(video && w.acc.some(id => id !== 'th' && id !== 'x'));
  $('c-cover').replaceChildren(...(cover ? [pic(cover), link('Remove cover', () => { delete o.cover; changed(); $('c-cover').querySelector('button').focus(); })] : [link('+ Video cover', () => $('c-cover-file').click())]));
}
$('c-kind').onchange = e => { w.options.kind = e.target.value; changed(); };
$('c-photos').onchange = e => { w.options.carousel = !!e.target.value; if (w.options.carousel) w.options.title ||= w.text.trim().split('\n')[0].slice(0, 100); changed(); };
for (const k of ['title', 'topic']) $('c-' + k).oninput = e => { w.options[k] = e.target.value; changed(); };
$('c-cover-file').onchange = async e => {
  const mine = w, [f] = e.target.files;
  e.target.value = '';
  if (!f) return;
  uploads++;
  try { const m = await api('POST', '/media?name=' + encodeURIComponent(f.name), f); if (m.kind !== 'image') throw new Error('A cover has to be a picture.'); files.set(m.id, m); mine.options.cover = m.id; if (w === mine) changed(); } catch (err) { tell(err); } finally { uploads--; }
};
const ALT_MAX = 1000;
function describe(m) {
  const mine = w, left = h('p', { class: 'left' }), box = h('textarea', { id: 'alt', maxlength: ALT_MAX, 'aria-describedby': 'alt-help', placeholder: 'A red kettle on a wooden table' });
  const count = () => { left.textContent = `${ALT_MAX - box.value.length} characters left`; };
  box.value = altOf(mine, m);
  box.oninput = () => { mine.alt[m.id] = box.value; count(); changed(); };
  count();
  sheet('Alt text', pic(m), h('label', { for: 'alt', id: 'alt-help' }, 'Say what is in the picture, for people who cannot see it.'), box, left, pill('Done', () => $('sheet').close(), 'primary'));
  $('sheet').addEventListener('close', () => $('c-media').querySelector(`[data-alt="${m.id}"]`)?.focus(), { once: true });
  box.focus();
}
function look() {
  const box = document.querySelector('.look'), bad = w.acc.length ? issue(view) : tried && ['Pick at least one place to post.'];
  $('c-issue').hidden = !bad;
  $('c-issue').replaceChildren(...(bad ? [bad[0], bad[1] && link(bad[1], bad[2])].filter(Boolean) : []));
  $('c-cost').hidden = !w.acc.includes('x');
  const price = t => t.trim() ? hasLink(t) ? .2 : .015 : 0, cost = (price(textOf('x')) || .015) + price(w.comment) + .005 * w.media.filter(m => altOf(w, m).trim()).length;
  $('c-cost').textContent = `X charges about $${+cost.toFixed(3)} for this${hasLink(textOf('x') + ' ' + w.comment) ? ', mostly for the link' : ''}.`;
  // While typing only the words change, so a PDF, video or carousel is not reloaded on every key.
  const key = JSON.stringify([view, w.acc.map(id => [id, !!issue(id)]), w.per[view], w.media.map(m => [m.url, altOf(w, m)]), w.options, w.date.toDateString()]);
  if (w.acc.length && box.dataset.key === key) {
    const fresh = postView(view, textOf(view), [], w.date, {}, w.comment, w.options);
    for (const part of ['.say', '.reply']) box.querySelector(part)?.replaceWith(fresh.querySelector(part));
    return;
  }
  box.dataset.key = w.acc.length ? key : '';
  if (!w.acc.length) return box.replaceChildren(h('p', { class: 'quote' }, 'Pick a place to post, and its preview shows here.'));
  const pick = id => { view = id; draw(); box.querySelector(`[data-tab=${id}]`)?.focus(); }, i = w.acc.indexOf(view), many = w.acc.length > 1;
  const keep = box.querySelector('.slide')?.scrollLeft;
  box.replaceChildren(...[tabs(w.acc, view, pick, issue), postView(view, textOf(view), w.media, w.date, w.alt, w.comment, w.options),
    many && link(`Make a separate version for ${ACC[view].name}`, () => separate(view))].filter(Boolean));
  if (keep) box.querySelector('.slide')?.scrollTo({ left: keep, behavior: 'instant' });
  let from;
  const pv = box.querySelector('.pv');
  pv.addEventListener('touchstart', e => { from = e.target.closest('.slide') ? null : e.touches[0].clientX; }, { passive: true });
  pv.addEventListener('touchend', e => { const d = e.changedTouches[0].clientX - from; if (from != null && many && Math.abs(d) > 60) pick(w.acc[(i + (d < 0 ? 1 : -1) + w.acc.length) % w.acc.length]); });
}
function ready(checkTime) {
  tried = true;
  const bad = w.acc.find(id => issue(id));
  if (bad) view = bad;
  draw();
  if (bad || !w.acc.length) { const el = $('c-issue'); mode('write'); el.focus(); el.scrollIntoView({ block: 'center' }); return false; }
  if (checkTime && w.date < now()) { toast('That time has already passed. Pick a later one.'); $('c-when').querySelector('input').focus(); return false; }
  return true;
}
async function commit(options) {
  if (busy) return;
  if (uploads) return toast('Your file is still being added. Try again in a moment.');
  busy = true;
  clearTimeout(saveTimer);
  const mine = w;
  try {
    await queue;
    const p = await save(mine, options);
    mine.done = finished = true;
    orig = p;
    lastAcc = [...mine.acc];
    $('composer').close();
    return p;
  } catch (e) { tell(e); } finally { busy = false; }
}
$('composer').querySelector('form').onsubmit = async e => { e.preventDefault(); if (!ready(true)) return; const p = await commit(); if (p) toast(`Scheduled for ${when(p.date)}.`); };
$('c-now').onclick = async () => {
  if (!ready(false)) return;
  const date = w.date, planned = orig?.status === 'scheduled';
  const p = await commit({ now: true });
  if (p) toast('Posting in a few seconds…', 'Undo', () => {
    const draft = !planned || date < now();
    save({ ...p, date }, { draft }).then(q => { if (draft) compose(q, q); else focusPost(q); toast(draft ? 'Stopped. It is a draft now.' : `Stopped. It is planned for ${when(date)} again.`); }, tell);
  }, 5);
};
$('composer').addEventListener('close', async () => {
  const kept = w, was = orig;
  was ? focusPost(was) : $('write').focus();
  if (finished || !dirty) return;
  if (!drafting()) return toast('Your changes were not saved.', 'Keep editing', () => { compose(kept, was); changed(); });
  if (!blank(kept) || kept.adding) {
    const ok = await autosave(kept);
    return toast(ok ? `Kept as a draft for ${when(kept.date)}.` : 'Your last changes could not be saved.', !ok && 'Open it again', () => { compose(kept, was); changed(); }, ok ? 6 : 30);
  }
  clearTimeout(saveTimer);
  await queue;
  if (kept.id) api('DELETE', '/posts/' + kept.id).then(r => apply(r.state), tell);
});
addEventListener('beforeunload', e => { if (uploads || $('composer').open && dirty && !finished && !(drafting() && $('c-saved').textContent === 'Draft saved')) e.preventDefault(); });
$('c-close').onclick = () => $('composer').close();
$('c-text').oninput = e => { w.text = e.target.value; changed(); };
$('c-comment').oninput = e => { w.comment = e.target.value; changed(); };
$('c-first').onclick = () => { commenting = true; draw(); $('c-comment').focus(); };
$('c-add').onclick = () => $('c-file').click();
$('c-file').onchange = e => { add(e.target.files); e.target.value = ''; };
async function add(list) {
  const mine = w, draft = drafting(), refused = [];
  mine.adding = (mine.adding || 0) + 1;
  for (const f of [...list]) {
    uploads++;
    $('c-add').textContent = 'Adding…';
    try { const m = await api('POST', '/media?name=' + encodeURIComponent(f.name), f); mine.media.push(m); files.set(m.id, m); if (m.kind === 'pdf') mine.options.title ||= f.name.replace(/\.pdf$/i, ''); if (w === mine && $('composer').open) changed(); } catch (e) { refused.push(e.message); }
    if (!--uploads) $('c-add').textContent = '+ Photo, video or PDF';
  }
  mine.adding--;
  if (refused.length) toast(refused.length > 1 ? `${refused.length} files were not added. ${refused[0]}` : refused[0], '', null, 10);
  // The window was closed before the upload ended.
  if (draft && !mine.done && mine.media.length && !(w === mine && $('composer').open)) toast(await autosave(mine) ? `Your file was added to the draft for ${when(mine.date)}.` : 'Your file could not be added to the draft.');
}
$('composer').addEventListener('paste', e => { if (e.clipboardData.files.length) { e.preventDefault(); add(e.clipboardData.files); } });
const hasFiles = e => e.dataTransfer?.types.includes('Files');
document.addEventListener('dragover', e => { if (hasFiles(e)) e.preventDefault(); });
document.addEventListener('drop', e => { if (hasFiles(e)) { e.preventDefault(); if (!$('composer').open) compose(); add(e.dataTransfer.files); } });

/* Folder import */
const FOLDERS = { facebook: 1, instagram: 1, threads: 1, linkedin: 1, 'linkedin-page': 1, x: 1 };
$('import').onclick = () => $('import-dir').click();
$('import-dir').onchange = async e => {
  const picked = new Map();
  for (const f of e.target.files) {
    const parts = f.webkitRelativePath.split('/'), i = parts.findIndex(p => /^\d{4}-\d{2}-\d{2}/.test(p)), rest = parts.slice(i + 1);
    if (i >= 0 && (rest.length === 1 && rest[0] === 'post.md' || rest.length === 2 && FOLDERS[rest[0]])) picked.set(parts.slice(i).join('/'), f);
  }
  e.target.value = '';
  if (!picked.size) return toast('No ideas found. Pick a folder whose name starts with a date, such as 2027-01-15-spring-menu, or a folder that holds such folders.', '', null, 10);
  try {
    const words = await Promise.all([...picked].map(async ([name, f]) => [name, name.endsWith('.md') ? await f.text() : '']));
    chooseIdeas(await api('POST', '/import', { zone, files: Object.fromEntries(words) }), picked);
  } catch (err) { tell(err); }
};
function chooseIdeas({ ideas: found, problems }, picked) {
  const have = new Set([...ideas.values()].map(i => i.source));
  for (const i of found) for (const p of i.posts) { p.date = p.hasTime ? new Date(p.at) : zoned(p.at.slice(0, 10), ACC[p.platform].usual || '09:00', zone); }
  const rows = found.filter(i => i.posts.length).map(i => {
    const late = i.posts.filter(p => p.date < now()).length, days = [...new Set(i.posts.map(p => dayName(p.date)))], untimed = i.posts.filter(p => !p.hasTime);
    const box = h('input', { type: 'checkbox', checked: !have.has(i.folder) && late < i.posts.length, onchange: () => count() });
    const say = [have.has(i.folder) && 'Already imported.', late === i.posts.length ? 'All in the past.' : late && `${late} in the past.`, untimed.length > 0 && `${untimed.length} without a time, set to ${new Intl.ListFormat('en').format([...new Set(untimed.map(p => clock(p.date)))])}.`, i.left.length && `Left out: ${i.left.join(', ')}.`].filter(Boolean);
    return { idea: i, box, el: h('label', { class: 'pick' }, box, h('span', {}, h('b', {}, i.name), h('small', {}, `${days.slice(0, 2).join(' and ')} · ${i.posts.length} ${i.posts.length === 1 ? 'post' : 'posts'}`), say.length > 0 && h('small', {}, say.join(' '))), h('span', { class: 'badges' }, [...new Set(i.posts.map(p => p.platform))].map(badge))) };
  });
  rows.sort((a, b) => b.box.checked - a.box.checked); // new and upcoming ones first
  const go = pill('', () => bringIn(rows.filter(r => r.box.checked).map(r => r.idea), picked), 'primary');
  const count = () => { const n = rows.filter(r => r.box.checked).length; go.textContent = n ? `Add ${n} as drafts` : 'Pick at least one'; go.disabled = !n; };
  count();
  sheet(`Found ${rows.length} ${rows.length === 1 ? 'idea' : 'ideas'}`, h('p', {}, 'They are added as drafts. Nothing goes out until you schedule it.'), problems.map(p => h('p', { class: 'issue' }, p)), h('div', { class: 'picks' }, rows.map(r => r.el)), go, cancel());
}
// One idea at a time, each saved whole or not at all, so a problem never leaves half an idea behind.
async function bringIn(list, picked) {
  const note = h('p', { role: 'status' }), failed = [];
  let stop = false, added = 0, first;
  sheet('Adding your ideas', note, pill('Stop', () => { stop = true; }));
  const halt = () => { stop = true; };
  $('sheet').addEventListener('close', halt);
  for (const [n, i] of list.entries()) {
    if (stop) break;
    const done = new Map();
    const put = async name => {
      if (!done.has(name)) { note.textContent = `${n + 1} of ${list.length}: ${i.name}, ${name.split('/').slice(1).join(', ')}`; done.set(name, (await api('POST', '/media?name=' + encodeURIComponent(name.split('/').pop()), picked.get(name))).id); }
      return done.get(name);
    };
    try {
      const out = [];
      for (const p of i.posts) {
        const media = [];
        for (const f of p.files || []) media.push(await put(f));
        const alt = Object.fromEntries(Object.entries(p.alt || {}).map(([f, t]) => [done.get(f), t]));
        out.push({ date: p.date, text: p.text, acc: [p.platform], per: {}, media, alt, comment: p.comment, options: { kind: p.kind === 'post' ? '' : p.kind, cover: p.cover ? await put(p.cover) : 0, title: p.title, topic: p.topic } });
      }
      apply((await api('POST', '/ideas', { name: i.name, notes: i.notes, source: i.folder, posts: out })).state);
      added++;
      first ||= i.posts.map(p => p.date).sort((a, b) => a - b)[0];
    } catch (err) { failed.push([i.name, err.message]); }
  }
  $('sheet').removeEventListener('close', halt);
  const said = `Added ${added} ${added === 1 ? 'idea' : 'ideas'} as drafts.`;
  if (failed.length) return sheet(said, failed.map(([name, why]) => h('div', { class: 'todo' }, h('strong', {}, `${name} was not added`), h('p', {}, why))), cancel());
  $('sheet').close();
  toast(stop ? `Stopped. ${said}` : said, first && 'Show', () => { if (key(first) < key(now())) showEarlier = true; render(); $('d' + key(first))?.scrollIntoView(); });
}

$('write').onclick = () => compose();
$('month-btn').onclick = () => { const show = $('month').hidden; $('month').hidden = !show; $('strip').hidden = show; $('month-btn').setAttribute('aria-expanded', String(show)); };
document.addEventListener('keydown', e => { if (e.key === 'n' && !e.metaKey && !e.ctrlKey && !e.altKey && !document.querySelector('dialog[open]') && !e.target.closest('input, textarea')) { e.preventDefault(); compose(); } });
apply(JSON.parse($('state').textContent));
// Shows posts going out while the page is open.
setInterval(() => { if (!document.hidden && !dragged) api('GET', '/state').then(r => apply(r.state), () => {}); }, 5000);
}
