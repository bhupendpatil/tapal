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
const commentable = id => id === 'fb' || linked(id);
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
const slot = day => { const nine = setDay(at(0, 9), day); return nine > now() ? nine : same(day, now()) ? soon() : nine; };

/* Server */
let posts = [], seen = '';
function apply({ accounts, media, posts: list }) {
  const text = JSON.stringify([accounts, media, list]);
  if (text === seen) return;
  seen = text;
  for (const a of accounts) if (ACC[a.id]) ACC[a.id].who = a.name;
  const files = new Map(media.map(m => [m.id, m]));
  const real = ids => ids.map(id => files.get(id)).filter(Boolean);
  posts = list.map(p => ({ ...p, date: new Date(p.date), media: real(p.media) }));
  for (const p of posts) for (const t of Object.values(p.targets)) if (t.sent) t.sent = { ...t.sent, at: new Date(t.sent.at), media: real(t.sent.media) };
  render();
}
async function api(method, path, body) {
  let r;
  try { r = await fetch(path, { method, body: body && !(body instanceof Blob) ? JSON.stringify(body) : body }); } catch { throw new Error('Tapal is not answering. Check that it is running.'); }
  if (r.status === 401) location = '/login';
  if (!r.ok) throw new Error((await r.text()).trim());
  return r.json();
}
const sent = (p, id) => p.targets?.[id]?.status === 'published';
async function save(p, { draft = false, now = false } = {}) {
  const acc = p.acc.filter(id => !sent(p, id));
  const r = await api('POST', '/posts', { id: p.id || 0, date: p.date, text: p.text, acc, per: Object.fromEntries(Object.entries(p.per).filter(([id]) => acc.includes(id))), media: p.media.map(m => m.id), alt: p.alt || {}, comment: p.comment || '', draft, now });
  apply(r.state);
  return posts.find(q => q.id === r.id);
}
const tell = e => toast(e.message);
let showEarlier = false, month = now(), lastAcc = ['fb', 'ig'], dragged = null;
const on = d => posts.filter(p => same(p.date, d)).sort((a, b) => a.date - b.date);

/* Toast */
let toastTimer;
function toast(msg, label, run, sec = 6) {
  (document.querySelector('dialog[open]') || document.body).append($('toast'));
  clearTimeout(toastTimer);
  $('toast').replaceChildren(h('div', {}, msg, label && pill(label, () => { $('toast').replaceChildren(); run(); })));
  toastTimer = setTimeout(() => $('toast').replaceChildren(), sec * 1000);
}
for (const d of document.querySelectorAll('dialog')) d.addEventListener('close', () => (document.querySelector('dialog[open]') || document.body).append($('toast')));

/* Home */
const canMove = p => ['scheduled', 'draft', 'missed', 'failed'].includes(p.status);
function dropOn(el, day) {
  el.addEventListener('dragover', e => { if (dragged) { e.preventDefault(); el.classList.add('over'); } });
  el.addEventListener('dragleave', e => { if (!el.contains(e.relatedTarget)) el.classList.remove('over'); });
  el.addEventListener('drop', e => { e.preventDefault(); el.classList.remove('over'); if (dragged) move(dragged, setDay(dragged.date, day)); dragged = null; });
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
  if (m.kind === 'image') return h('img', { class: 'pic', src: m.url, alt, draggable: 'false' });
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
function shots(id, list, alt) {
  if (!list.length) return id === 'ig' && h('div', { class: 'shots blank' }, 'Your photo or video goes here');
  const slide = ['ig', 'th'].includes(id) && list.length > 1, shown = slide ? list : list.slice(0, 4);
  return h('div', { class: `shots ${slide ? 'slide' : 'n' + shown.length}`, tabindex: slide ? '0' : null, role: 'group', 'aria-label': `${list.length} attached` },
    shown.map((m, i) => h('div', {}, m.kind === 'video' ? h('video', { src: m.url, controls: true, playsinline: true, preload: 'metadata' }) : m.kind === 'pdf' ? h('iframe', { src: m.url + '#toolbar=0&navpanes=0&view=FitH', title: m.name }) : pic(m, altOf({ alt }, m)), !slide && i === 3 && list.length > 4 && h('b', { class: 'plus' }, `+${list.length - 4}`))));
}
function postView(id, text, list, date, alt, comment) {
  const a = ACC[id], over = size(id, text) > a.limit, fits = over ? (id === 'x' && /https?:/.test(text) ? text.length : [...text].slice(0, a.limit).join('').length) : text.length;
  const face = h('span', { class: 'face', 'aria-hidden': 'true' }, a.who.replace('@', '')[0]?.toUpperCase());
  const words = h('p', { class: text ? 'say' : 'say none' }, text ? [text.slice(0, fits), over && h('mark', {}, text.slice(fits))] : 'Your words appear here.');
  const time = fmt(date, { day: 'numeric', month: 'short' }), media = shots(id, list, alt);
  const reply = commentable(id) && h('div', { class: 'reply', hidden: !comment }, face.cloneNode(true), h('p', {}, h('strong', {}, a.who), comment));
  const head = sub => h('header', {}, face, h('div', {}, h('strong', {}, a.who), sub && h('small', {}, sub)));
  const body = {
    fb: () => [head(`${time} · Public`), words, media, row(['thumb', 'Like'], ['talk', 'Comment'], ['send', 'Share'])],
    ig: () => [head(), media, row(['heart'], ['talk'], ['send']), h('div', { class: 'cap' }, h('strong', {}, a.who.replace('@', '')), ' ', words), h('small', { class: 'cap' }, time)],
    th: () => [face, h('div', { class: 'side' }, h('div', {}, h('strong', {}, a.who.replace('@', '')), h('small', {}, ' ' + time)), words, media, row(['heart'], ['talk'], ['again'], ['send']))],
    x: () => [face, h('div', { class: 'side' }, h('div', {}, h('strong', {}, a.who.replace('@', '')), h('small', {}, ` ${a.who} · ${time}`)), words, media, row(['talk'], ['again'], ['heart'], ['send']))],
    li: () => [head(`${time} · Anyone`), words, media, row(['thumb', 'Like'], ['talk', 'Comment'], ['again', 'Repost'], ['send', 'Send'])],
  }[id === 'lp' ? 'li' : id]();
  return h('article', { class: 'pv pv-' + (id === 'lp' ? 'li' : id), 'data-p': id, 'aria-label': `${a.name} preview` }, body, reply);
}
const tabs = (ids, now, pick, bad = () => false) => ids.length > 1 && h('div', { class: 'tabs', role: 'group', 'aria-label': 'Preview for' }, ids.map(id =>
  h('button', { type: 'button', 'data-p': id, 'data-tab': id, 'aria-pressed': String(id === now), 'aria-label': ACC[id].name + (bad(id) ? ', needs a fix' : ''), onclick: () => pick(id) }, h('span', { class: 'badge' }, ACC[id].mark), id === now && ACC[id].name, bad(id) && h('b', {}, '!'))));
// A preview that is only for looking at, for posts that can no longer be changed.
function shown(p) {
  const box = h('div', { class: 'shown' });
  const view = id => { const s = p.targets[id].sent; return s ? postView(id, s.text, s.media, s.at, s.alt, s.comment) : postView(id, p.per[id] ?? p.text, p.media, p.date, p.alt, p.comment); };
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
const group = d => dropOn(h('section', { class: 'group', id: 'd' + key(d) }, h('h2', {}, dayName(d)), on(d).map(card)), d);
const badComments = p => p.acc.filter(id => ['failed', 'unknown'].includes(p.targets[id].comment));
function todo() {
  return [...posts.filter(p => BAD.includes(p.status)).map(p => {
    const why = Object.values(p.targets).find(t => t.status === p.status).error;
    if (p.status === 'unknown') return [`This may already be on ${which(p, 'unknown')}`, p.text, 'Check it', () => check(p)];
    if (p.status === 'failed') return [`This did not go out on ${which(p, 'failed')}`, `${p.text} ${why}`, 'Fix it', closing(() => compose(p, p))];
    return ['This post was missed', `${p.text} ${why}`, 'Pick a new time', () => mover(p)];
  }), ...posts.flatMap(p => badComments(p).map(id => [p.targets[id].comment === 'unknown' ? `The first comment may be missing on ${ACC[id].name}` : `The first comment is missing on ${ACC[id].name}`, `${p.comment} ${p.targets[id].commentError}`, 'Sort it out', () => checkComment(p, id)]))];
}
function render() {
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
    !next.length && h('p', { class: 'group' }, 'Nothing planned yet. Tap a day above to fill it.')].filter(Boolean));
  drawMonth();
}
function drawMonth() {
  const first = new Date(month.getFullYear(), month.getMonth(), 1), start = plus(first, -((first.getDay() + 6) % 7));
  const go = n => { month = new Date(month.getFullYear(), month.getMonth() + n, 1); drawMonth(); $('month').querySelectorAll('.round')[n < 0 ? 0 : 1].focus(); };
  $('month').replaceChildren(h('header', {}, h('h2', {}, fmt(first, { month: 'long', year: 'numeric' })),
    h('button', { type: 'button', class: 'round', 'aria-label': 'Previous month', onclick: () => go(-1) }, '‹'), h('button', { type: 'button', class: 'round', 'aria-label': 'Next month', onclick: () => go(1) }, '›')),
    h('div', { class: 'grid' }, Array.from({ length: 42 }, (_, i) => plus(start, i)).filter((d, i) => i < 35 || plus(start, 35).getMonth() === first.getMonth()).map(d => { const b = dropOn(dayButton(d, () => goDay(d)), d); if (d.getMonth() !== first.getMonth()) b.classList.add('out'); return b; })));
}
const focusPost = p => (document.querySelector(`[data-id="${p.id}"]`) || $('write')).focus();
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
  $('sheet').replaceChildren(h('h2', { id: 'sheet-h' }, title), ...kids.flat().filter(Boolean));
  $('sheet').setAttribute('aria-labelledby', 'sheet-h');
  if (!$('sheet').open) $('sheet').showModal();
}
const closing = f => () => { $('sheet').close(); f(); };
const cancel = () => pill('Close', () => $('sheet').close());
$('sheet').addEventListener('click', e => { if (e.target === $('sheet')) { const r = $('sheet').getBoundingClientRect(); if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) $('sheet').close(); } });
function menu(p) {
  sheet(when(p.date), h('p', { class: 'quote' }, p.text),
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
const duplicate = p => compose({ acc: [...p.acc], text: p.text, media: [...p.media], alt: { ...p.alt }, comment: p.comment, per: { ...p.per }, date: slot(at(1, 9)) });
function picker(get, set, days = 14) {
  const box = h('div', { class: 'days' }), time = h('input', { type: 'time', 'aria-label': 'Time', onchange: () => { const [a, b] = time.value.split(':'); if (b) { const d = new Date(get()); d.setHours(a, b); set(d); draw(); } } });
  const date = h('input', { type: 'date', 'aria-label': 'Another date', onchange: () => { const d = new Date(date.value + 'T' + hm(get())); if (!isNaN(d)) { set(d); draw(); } } });
  const late = h('p', { class: 'issue late', role: 'status', hidden: true }, 'That time has already passed. Pick a later one.');
  const draw = () => { late.hidden = get() >= now(); date.min = key(now()); box.replaceChildren(...Array.from({ length: days }, (_, i) => dayButton(at(i, 0), () => { let d = setDay(get(), at(i, 0)); if (d < now()) d = soon(); set(d); draw(); box.children[i].focus(); }, same(at(i, 0), get())))); time.value = hm(get()); date.value = key(get()); };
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
let w = null, orig = null, uploads = 0, busy = false, saveTimer, queue = Promise.resolve(), view = null, only = null, tried = false, finished = false, dirty = false, commenting = false;
const textOf = id => w.per[id] ?? w.text;
const hasLink = t => /https?:\/\/\S+|\bwww\.\S+|\b[a-z0-9-]+\.(com|org|net|in|io|co|shop|app|dev)\b/i.test(t);
const size = (id, t) => id === 'x' ? [...t.replace(/https?:\/\/\S+/g, 'x'.repeat(23))].length : [...t].length;
function issue(id) {
  const t = textOf(id), over = size(id, t) - ACC[id].limit, pdf = w.media.some(m => m.kind === 'pdf');
  if (over > 0) return [`${over} characters too long for ${ACC[id].name}.`, only === id ? null : `Write a shorter one for ${ACC[id].name}`, () => { only = id; draw(); $('c-text').focus(); }];
  if (pdf && !linked(id)) return ['PDFs only work on LinkedIn.', `Leave out ${ACC[id].name}`, () => toggle(id)];
  if (pdf && w.media.length > 1) return ['LinkedIn takes a PDF on its own.', 'Remove the PDF', () => { w.media = w.media.filter(m => m.kind !== 'pdf'); changed(); }];
  if (id === 'ig' && !w.media.length && (t || tried)) return ['Instagram needs a photo or video.', 'Add one', () => $('c-file').click()];
  if (tried && !t.trim() && !w.media.length) return ['There is nothing to post yet.', 'Write something', () => $('c-text').focus()];
}
// Narrow windows show writing or preview, one at a time. Wide ones show both.
function mode(m) {
  $('composer').dataset.mode = m;
  for (const b of $('c-mode').children) b.setAttribute('aria-pressed', String(b.dataset.mode === m));
}
$('c-mode').onclick = e => { if (e.target.dataset.mode) { mode(e.target.dataset.mode); $('composer').scrollTop = 0; } };
function compose(from = {}, post = null) {
  orig = post;
  w = { id: post?.id, acc: (from.acc || lastAcc).filter(id => !post || !sent(post, id)), text: from.text || '', per: { ...from.per }, media: [...(from.media || [])], alt: { ...from.alt }, comment: from.comment || '', date: from.date > now() ? from.date : soon() };
  view = w.acc[0]; only = null; tried = finished = dirty = false; commenting = !!w.comment;
  $('c-saved').textContent = '';
  $('c-when').replaceChildren(h('legend', {}, 'When'), ...picker(() => w.date, d => { w.date = d; changed(); }, 7));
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
function autosave() {
  clearTimeout(saveTimer);
  const mine = w;
  return queue = queue.then(async () => {
    let note = '';
    if (!mine.done && (mine.id || !blank(mine))) {
      try { const p = await save(mine, { draft: true }); mine.id = p.id; if (w === mine) orig = p; note = 'Draft saved'; } catch (e) { note = 'Not saved. ' + e.message; }
    }
    if (w === mine) $('c-saved').textContent = note;
  });
}
function toggle(id) {
  const adding = !w.acc.includes(id);
  w.acc = Object.keys(ACC).filter(a => a === id ? adding : w.acc.includes(a));
  if (only === id) only = null;
  view = adding ? id : w.acc.includes(view) ? view : w.acc[0];
  changed();
}
function draw() {
  const keep = document.activeElement?.dataset?.acc;
  $('c-acc').replaceChildren(...Object.entries(ACC).map(([id, a]) => { const bad = w.acc.includes(id) && issue(id); return h('button', { type: 'button', class: 'acc', 'data-p': id, 'data-acc': id, 'aria-pressed': String(w.acc.includes(id)), 'aria-label': a.name + (bad ? ', needs a fix' : ''), onclick: () => toggle(id) }, h('span', {}, a.mark), a.name, bad && h('b', {}, '!')); }));
  if (keep) $('c-acc').querySelector(`[data-acc=${keep}]`)?.focus();
  $('c-only').hidden = !only;
  if (only) $('c-only').replaceChildren(`Writing only for ${ACC[only].name}. `, link('Done', () => { only = null; draw(); }), ' ', link('Use the same text again', () => { delete w.per[only]; only = null; changed(); }));
  const t = only ? textOf(only) : w.text;
  if ($('c-text').value !== t) $('c-text').value = t;
  const tight = (only ? [only] : w.acc.filter(a => !(a in w.per))).sort((a, b) => ACC[a].limit - size(a, t) - ACC[b].limit + size(b, t))[0];
  const left = tight && ACC[tight].limit - size(tight, t);
  $('c-count').textContent = !tight || left > 300 ? '' : left < 0 ? `${-left} too many for ${ACC[tight].name}` : `${left} left for ${ACC[tight].name}`;
  $('c-media').replaceChildren(...w.media.map((m, i) => h('li', {}, pic(m), m.kind === 'image' && h('button', { type: 'button', class: 'alt', 'data-alt': m.id, 'aria-label': `${altOf(w, m) ? 'Edit' : 'Add'} alt text for ${m.name}`, onclick: () => describe(m) }, altOf(w, m) ? '✓ Alt text' : '+ Alt text'), h('button', { type: 'button', class: 'round', 'aria-label': `Remove ${m.name}`, onclick: () => { w.media.splice(i, 1); changed(); $('c-add').focus(); } }, '✕'))));
  const can = w.acc.some(commentable);
  $('c-first').hidden = !can || commenting;
  $('c-comment-box').hidden = !can || !commenting;
  if ($('c-comment').value !== w.comment) $('c-comment').value = w.comment;
  $('c-comment-on').textContent = new Intl.ListFormat('en').format(w.acc.filter(commentable).map(id => ACC[id].name));
  $('c-go').textContent = orig && orig.status === 'scheduled' ? 'Save changes' : 'Schedule';
  look();
}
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
  const x = w.acc.includes('x');
  $('c-cost').hidden = !x;
  $('c-cost').textContent = x && hasLink(textOf('x')) ? 'X charges about $0.20 for this post because it has a link.' : 'X charges about $0.015 for this post.';
  // While typing only the words change, so a PDF, video or carousel is not reloaded on every key.
  const key = JSON.stringify([view, w.acc.map(id => [id, !!issue(id)]), only, view in w.per, w.media.map(m => [m.url, altOf(w, m)]), w.date.toDateString()]);
  if (w.acc.length && box.dataset.key === key) {
    const fresh = postView(view, textOf(view), [], w.date, {}, w.comment);
    for (const part of ['.say', '.reply']) box.querySelector(part)?.replaceWith(fresh.querySelector(part));
    return;
  }
  box.dataset.key = w.acc.length ? key : '';
  if (!w.acc.length) return box.replaceChildren(h('p', { class: 'quote' }, 'Pick a place to post, and its preview shows here.'));
  const pick = id => { view = id; only = null; draw(); box.querySelector(`[data-tab=${id}]`)?.focus(); }, i = w.acc.indexOf(view), many = w.acc.length > 1;
  const keep = box.querySelector('.slide')?.scrollLeft;
  box.replaceChildren(...[tabs(w.acc, view, pick, issue), postView(view, textOf(view), w.media, w.date, w.alt, w.comment),
    many && only !== view && link(view in w.per ? `Edit the text for ${ACC[view].name}` : `Write different text for ${ACC[view].name}`, () => { only = view; mode('write'); draw(); $('c-text').focus(); })].filter(Boolean));
  if (keep) box.querySelector('.slide')?.scrollTo({ left: keep, behavior: 'instant' });
  let from;
  const pv = box.querySelector('.pv');
  pv.addEventListener('touchstart', e => { from = e.target.closest('.slide') ? null : e.touches[0].clientX; }, { passive: true });
  pv.addEventListener('touchend', e => { const d = e.changedTouches[0].clientX - from; if (from != null && many && Math.abs(d) > 60) pick(w.acc[(i + (d < 0 ? 1 : -1) + w.acc.length) % w.acc.length]); });
}
function ready(checkTime) {
  tried = true;
  const bad = w.acc.find(issue);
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
  const p = await commit({ now: true });
  if (p) toast('Posting in a few seconds…', 'Undo', () => save(p, { draft: true }).then(q => { compose(q, q); toast('Stopped. It is a draft now.'); }, tell), 5);
};
$('composer').addEventListener('close', async () => {
  const kept = w, was = orig;
  was ? focusPost(was) : $('write').focus();
  if (finished || !dirty) return;
  if (!drafting()) return toast('Your changes were not saved.', 'Keep editing', () => { compose(kept, was); changed(); });
  if (!blank(kept)) { await autosave(); return toast(kept.id ? `Kept as a draft for ${when(kept.date)}.` : 'This draft could not be saved.', !kept.id && 'Open it again', () => { compose(kept); changed(); }); }
  clearTimeout(saveTimer);
  await queue;
  if (kept.id) api('DELETE', '/posts/' + kept.id).then(r => apply(r.state), tell);
});
$('c-close').onclick = () => $('composer').close();
$('c-text').oninput = e => { if (only) w.per[only] = e.target.value; else w.text = e.target.value; changed(); };
$('c-comment').oninput = e => { w.comment = e.target.value; changed(); };
$('c-first').onclick = () => { commenting = true; draw(); $('c-comment').focus(); };
$('c-add').onclick = () => $('c-file').click();
$('c-file').onchange = e => { add(e.target.files); e.target.value = ''; };
async function add(list) {
  const mine = w;
  for (const f of [...list]) {
    uploads++;
    $('c-add').textContent = 'Adding…';
    try { const m = await api('POST', '/media?name=' + encodeURIComponent(f.name), f); mine.media.push(m); if (w === mine && $('composer').open) changed(); } catch (e) { tell(e); }
    if (!--uploads) $('c-add').textContent = '+ Photo, video or PDF';
  }
}
$('composer').addEventListener('paste', e => { if (e.clipboardData.files.length) { e.preventDefault(); add(e.clipboardData.files); } });
const files = e => e.dataTransfer?.types.includes('Files');
document.addEventListener('dragover', e => { if (files(e)) e.preventDefault(); });
document.addEventListener('drop', e => { if (files(e)) { e.preventDefault(); if (!$('composer').open) compose(); add(e.dataTransfer.files); } });

$('write').onclick = () => compose();
$('month-btn').onclick = () => { const show = $('month').hidden; $('month').hidden = !show; $('strip').hidden = show; $('month-btn').setAttribute('aria-expanded', String(show)); };
document.addEventListener('keydown', e => { if (e.key === 'n' && !e.metaKey && !e.ctrlKey && !e.altKey && !document.querySelector('dialog[open]') && !e.target.closest('input, textarea')) { e.preventDefault(); compose(); } });
apply(JSON.parse($('state').textContent));
// Shows posts going out while the page is open.
setInterval(() => { if (!document.hidden && !dragged) api('GET', '/state').then(r => apply(r.state), () => {}); }, 5000);
}
