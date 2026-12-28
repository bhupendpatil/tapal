'use strict';
// The home page: the day strip, cards, the month and dragging.

const canMove = p => ['scheduled', 'draft', 'missed', 'failed'].includes(p.status);
function dropOn(el, day) {
  el.addEventListener('dragover', e => { if (dragged) { e.preventDefault(); el.classList.add('over'); } });
  el.addEventListener('dragleave', e => { if (!el.contains(e.relatedTarget)) el.classList.remove('over'); });
  el.addEventListener('drop', e => { e.preventDefault(); el.classList.remove('over'); if (dragged?.whole) moveIdea(dragged.whole, dragged.date, day); else if (dragged) move(dragged, setDay(dragged.date, day)); dragged = null; });
  return el;
}
function dayButton(d, onclick, pressed, inside) {
  const list = on(d), dots = [...new Set(list.flatMap(p => p.acc))].slice(0, 3);
  return h('button', { type: 'button', class: `day ${list.length ? 'busy' : ''} ${same(d, now()) ? 'today' : ''}`, 'aria-pressed': pressed == null ? null : String(pressed),
    'aria-label': `${dayName(d)}, ${list.length ? list.length + (list.length === 1 ? ' post' : ' posts') : 'free'}`, onclick },
    !inside && h('small', {}, same(d, now()) ? 'Today' : fmt(d, { weekday: 'short' })), h('span', { class: 'date' }, d.getDate()),
    inside && list.slice(0, 2).map(p => h('span', { class: 'mini' }, p.media[0]?.kind === 'image' && pic(p.media[0]), clock(p.date))),
    inside && list.length > 2 && h('span', { class: 'mini' }, `+${list.length - 2} more`),
    h('span', { class: 'dots' }, dots.length ? dots.map(p => h('i', { 'data-p': p })) : (inside || pressed == null) && key(d) >= key(now()) ? '+' : ''));
}
// Shows the days around this one, unless its page is open already.
function reveal(d) {
  picked = month = d;
  if (page !== 'month' && !(page === 'past' && key(d) < key(now()))) { page = 'week'; week = Math.floor(Math.round((setDay(at(0, 12), d) - at(0, 12)) / 864e5) / 7) * 7; }
  render();
}
function goDay(d) {
  if (!on(d).length) return key(d) < key(now()) ? toast('Nothing was posted that day.') : compose({ date: slot(d) });
  reveal(d);
  const el = $('d' + key(d));
  el.scrollIntoView({ block: 'nearest', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' });
  el.querySelector('.open').focus({ preventScroll: true });
}
const badge = id => h('span', { class: 'badge', 'data-p': id, title: ACC[id].name }, h('span', { 'aria-label': ACC[id].name, role: 'img' }, sign(id)));
const altOf = (p, m) => p.alt?.[m.id] || '';
// Safari shows a video as an empty box until it has a place to start.
const near = new IntersectionObserver(list => { for (const e of list) if (e.isIntersecting) { near.unobserve(e.target); e.target.src = e.target.dataset.src; } }, { rootMargin: '300px' }); // videos cannot wait by themselves, as pictures do
function pic(m, alt = '', whole = false) {
  if (m.gone) return h('div', { class: 'pic gone', title: m.name }, h('small', {}, `${{ image: 'Picture', video: 'Video' }[m.kind] || 'PDF'} deleted after posting`));
  if (m.kind === 'image') return h('img', { class: 'pic', loading: 'lazy', decoding: 'async', src: whole || m.url.endsWith('.gif') ? m.url : m.url.replace('/media/', '/small/'), alt, draggable: 'false' });
  if (m.kind === 'video') {
    const v = h('video', { class: 'pic', 'data-src': m.url + '#t=0.001', muted: true, playsinline: true, preload: 'metadata' });
    near.observe(v);
    return v;
  }
  return h('div', { class: 'pic pdf' }, h('b', {}, 'PDF'), h('small', {}, m.name));
}

const TAG = { draft: 'Draft', scheduled: 'Planned', publishing: 'Sending', published: 'Posted', missed: 'Missed', failed: 'Failed', unknown: 'Check this' };
const BAD = ['missed', 'failed', 'unknown'];
const which = (p, status) => new Intl.ListFormat('en').format(p.acc.filter(id => p.targets[id].status === status).map(id => ACC[id].name));
// What the user wanted to remember on the day itself, until the posts are out.
function noteOf(list) {
  const notes = same(list[0].date, now()) && list.some(movable) && ideas.get(list[0].idea)?.notes.trim();
  return notes && h('span', { class: 'words note' }, h('b', {}, 'Before posting: '), notes.slice(0, 300)); // the rest is one tap away
}
function card(p) {
  const el = h('article', { class: `card ${p.status === 'draft' ? 'draft' : ''}`, draggable: String(canMove(p)),
    ondragstart: e => { dragged = p; e.dataTransfer.setData('text/plain', p.text); el.classList.add('dragging'); },
    ondragend: () => { dragged = null; el.classList.remove('dragging'); } },
    p.media[0] && pic(p.media[0]),
    h('a', { href: '#post-' + p.id, class: 'open', draggable: String(canMove(p)), 'data-id': p.id, onclick: e => { e.preventDefault(); open(p); } },
      h('span', { class: 'meta' }, h('time', {}, clock(p.date)), h('span', { class: 'badges' }, p.acc.map(badge)), p.acc.length < 4 && h('span', { class: 'names', 'aria-hidden': 'true' }, p.acc.map(id => ACC[id].name).join(', ')), tagOf(p), badComments(p).length > 0 && h('span', { class: 'tag bad' }, 'Comment missing')),
      h('span', { class: 'words' }, p.text || (p.media[0]?.name ?? 'No text yet')), page === 'past' && didOf([p]), noteOf([p])),
    h('button', { type: 'button', class: 'round more', 'aria-label': `More for ${when(p.date)}, ${p.text.slice(0, 40)}`, onclick: () => menu(p) }, '⋯'));
  return el;
}
// Posts from one idea share one card on each day.
function cards(d, list = on(d)) {
  const mine = i => list.filter(p => p.idea === i), done = new Set();
  return list.map(p => {
    if (!p.idea || mine(p.idea).length < 2) return card(p);
    if (done.has(p.idea)) return null;
    done.add(p.idea);
    return ideaCard(ideas.get(p.idea), mine(p.idea));
  });
}
const halfway = p => (p.status === 'failed' || p.status === 'missed') && begun(p);
const handed = p => p.status === 'unknown' && p.targets[p.acc.find(id => p.targets[id].status === 'unknown')].hand;
const ahead = p => p.status === 'published' && p.date - now() > 6e4; // only the scheduler of X has a post before its time; "Post now" is a few seconds ahead
const tagOf = p => TAG[p.status] && h('span', { class: 'tag ' + (p.status === 'unknown' ? 'check' : BAD.includes(p.status) ? 'bad' : { published: 'good', scheduled: 'plain' }[p.status] || '') }, halfway(p) ? 'Partly posted' : handed(p) ? 'Post it now' : ahead(p) ? 'Scheduled on X' : p.status === 'scheduled' && isOut(p) ? 'Partly posted' : TAG[p.status]);
const kindFor = p => p.acc.map(id => kindOf(id, p.options)).find(Boolean);
function ideaCard(idea, list) {
  const cover = list.find(p => p.media[0]?.kind === 'image' && !p.media[0].gone)?.media[0] || files.get(list.find(p => p.options.cover)?.options.cover) || list.find(p => p.media[0])?.media[0];
  const worst = list.find(p => BAD.includes(p.status)) || (list.every(p => p.status === list[0].status) && list[0]) || list.find(p => p.status === 'draft');
  const free = list.some(movable), el = h('article', { class: 'card', draggable: String(free),
    ondragstart: e => { dragged = { whole: idea.id, date: list[0].date }; e.dataTransfer.setData('text/plain', idea.name); el.classList.add('dragging'); },
    ondragend: () => { dragged = null; el.classList.remove('dragging'); } }, cover && pic(cover),
    h('a', { href: '#idea-' + idea.id, class: 'open', draggable: String(free), 'data-idea': idea.id, onclick: e => { e.preventDefault(); ideaSheet(idea.id); } },
      h('span', { class: 'words' }, h('strong', {}, idea.name)),
      h('span', { class: 'meta' }, h('time', {}, [...new Set([list[0], list.at(-1)].map(p => clock(p.date)))].join(' to ')), h('span', { class: 'badges' }, [...new Set(list.flatMap(p => p.acc))].map(badge)), worst && tagOf(worst)), page === 'past' && didOf(list), noteOf(list)));
  return el;
}

const addTo = d => key(d) >= key(now()) && h('button', { type: 'button', class: 'add', 'aria-label': `Add a post, ${dayName(d)}`, onclick: () => compose({ date: slot(d) }) }, '+ Add');
const group = (d, list) => dropOn(h('section', { class: 'group', id: 'd' + key(d) }, h('h2', {}, dayName(d)), cards(d, list), !list && addTo(d)), d);
const outOf = p => p.acc.filter(id => sent(p, id) && outAt(p, id) - now() < 6e4), isOut = p => outOf(p).length > 0;
const outOn = p => new Date(Math.max(...outOf(p).map(id => outAt(p, id)))); // not p.date: the rest may be planned for later
const badComments = p => p.acc.filter(id => ['failed', 'unknown'].includes(p.targets[id].comment));
function todo() {
  return [...posts.filter(p => BAD.includes(p.status)).map(p => {
    const why = Object.values(p.targets).find(t => t.status === p.status).error;
    if (handed(p)) return ['It is time to post this on X', p.text, 'Post it', () => check(p), true];
    if (p.status === 'unknown') return [`This may already be on ${which(p, 'unknown')}`, p.text, 'Check it', () => check(p), true];
    if (halfway(p)) return [`Only part of this went out on ${ACC[begun(p)].name}`, `${p.text} ${p.targets[begun(p)].error}`, 'Sort it out', () => stopped(p)];
    if (p.status === 'failed') return [`This did not go out on ${which(p, 'failed')}`, `${p.text} ${why}`, 'Fix it', closing(() => compose(p, p))];
    return ['This post was missed', `${p.text} ${why}`, 'Pick a new time', () => mover(p)];
  }), ...Object.keys(ACC).filter(id => ACC[id].expires && ACC[id].expires < Date.now() + 7 * 864e5).map(id => {
    const on = fmt(new Date(ACC[id].expires), { day: 'numeric', month: 'long' });
    return ACC[id].expires < Date.now() ? [`Your ${ACC[id].name} login has ended`, `It ended on ${on}. Nothing goes out there until you connect again.`, 'Open Accounts', settings]
      : [`Your ${ACC[id].name} login ends soon`, `It ends on ${on}. Connect again before then.`, 'Open Accounts', settings, true];
  }), ...posts.flatMap(p => badComments(p).map(id => handReply(p, id) ? ['It is time to add your first reply on X', p.comment, 'Add it', () => checkComment(p, id), true] : [p.targets[id].comment === 'unknown' ? `The first comment may be missing on ${ACC[id].name}` : `The first comment is missing on ${ACC[id].name}`, `${p.comment} ${p.targets[id].commentError}`, 'Sort it out', () => checkComment(p, id), p.targets[id].comment === 'unknown']))];
}
// Drawing again must not lose the place of someone who uses the keyboard.
function render() {
  const el = document.activeElement, box = el?.closest('.card'), n = box && [...box.querySelectorAll('a, button')].indexOf(el);
  const post = box?.querySelector('.open')?.dataset, day = box?.closest('[id]')?.id;
  const area = el?.closest('#needs, #head, #range, #month, #feed'), all = () => [...area.querySelectorAll('a, button')], said = b => b?.getAttribute('aria-label') || b?.textContent, i = area && all().indexOf(el);
  drawHome();
  if (!area || el.isConnected) return;
  if (!box) return [all()[i], ...all()].find(b => said(b) === said(el))?.focus({ preventScroll: true });
  document.querySelector(post.id ? `.card:has([data-id="${post.id}"])` : `#${day} .card:has([data-idea="${post.idea}"])`)?.querySelectorAll('a, button')[n]?.focus({ preventScroll: true });
}
const calendar = () => page === 'week' || page === 'month';
function show(to) {
  const same = page === to;
  page = to;
  week = 0;
  picked = month = now();
  if (!same) scrollTo(0, 0);
  $('feed').replaceChildren(); // Settings keep what is typed until they are opened again
  render();
}
const title = (text, ...more) => [h('h1', { tabindex: '-1' }, text), ...more];
// The first thing to read: what happens next, in one sentence.
function hero() {
  if (live && !offered().length) return [h('div', {}, ...title('Welcome to Tapal.', h('p', {}, 'Connect Facebook, Instagram or another account, then write your first post. Nothing goes out until you say so.')),
    h('div', { class: 'doing' }, pill('Connect an account', settings, 'primary'), h('a', { class: 'pill', href: '/guide' }, 'Read the guide')))];
  const p = posts.filter(q => waits(q) && q.date > now()).sort((a, b) => a.date - b.date)[0];
  const drafts = posts.filter(q => q.status === 'draft').length;
  if (!p) return [h('div', {}, ...title(drafts || todo().length ? 'Nothing is scheduled right now.' : posts.some(isOut) ? 'All done. Nothing more is planned.' : 'Nothing is planned yet.',
    h('p', {}, drafts === 1 ? 'You have 1 draft. It does not go out until you schedule it.' : drafts ? `You have ${drafts} drafts. They do not go out until you schedule them.` : 'Write a post, pick a day, and Tapal sends it for you.')), h('div', { class: 'doing' }, pill('Write a post', () => compose(), 'primary'), !posts.length && h('a', { class: 'pill', href: '/guide' }, 'New here? Read the guide')))];
  const left = p.acc.filter(id => p.targets[id].status === 'scheduled'), hand = left.filter(id => ACC[id].hand && !ACC[id].expires), auto = left.filter(id => !hand.includes(id)), list = ids => new Intl.ListFormat('en').format(ids.map(id => ACC[id].name));
  const day = dayName(p.date).replace(/^To/, 'to'), more = posts.filter(q => waits(q) && q.date > now()).length - 1;
  return [h('div', {}, ...title(auto.length ? `Your next post goes out ${/^to/.test(day) ? '' : 'on '}${day} at ${clock(p.date)}.` : `Your next post is for ${list(hand)}, ${day} at ${clock(p.date)}.`,
    h('p', { class: 'words' }, p.text && `“${p.text}”`), h('p', {}, auto.length > 0 && `It goes to ${list(auto)} by itself. `, hand.length > 0 && `On ${list(hand)}, you post it yourself, and Tapal helps you. `, more > 0 && `${more} more ${more === 1 ? 'is' : 'are'} planned after it.`)),
    h('div', { class: 'doing' }, pill('See or change it', () => open(p), 'primary'), pill('More', () => menu(p)))), p.media[0]?.kind === 'image' && !p.media[0].gone && pic(p.media[0])].filter(Boolean);
}
// ask: a question or a reminder, not a failure.
const todoList = list => list.map(([t, d, l, run, ask]) => h('div', { class: ask ? 'todo ask' : 'todo' }, h('div', {}, h('strong', {}, t), h('p', { class: 'quote' }, d)), pill(l, run)));
function drawNeeds() {
  const all = calendar() ? todo() : [], few = 3;
  $('needs').replaceChildren(...(all.length ? [h('h2', {}, 'Needs you'), ...todoList(all.slice(0, few)), all.length > few && pill(`Show all ${all.length}`, () => sheet('Needs you', todoList(todo()), cancel()))].filter(Boolean) : []));
}
// One day of the week: its posts, and a place to add one.
const column = d => dropOn(h('section', { class: `col ${same(d, now()) ? 'today' : ''} ${on(d).length ? '' : 'free'}`, id: 'd' + key(d), 'aria-label': dayName(d) },
  h('h2', {}, h('span', {}, same(d, now()) ? 'Today' : fmt(d, { weekday: 'short' })), h('b', {}, d.getDate())), cards(d), addTo(d)), d);
function drawRange() {
  const step = n => () => { page === 'month' ? month = new Date(month.getFullYear(), month.getMonth() + n, 1) : week += 7 * n; render(); $('range').querySelectorAll('.round')[n < 0 ? 0 : 1].focus(); }, a = at(week, 0), b = at(week + 6, 0), t = now();
  const span = a.getMonth() === b.getMonth() ? `${a.getDate()} to ${fmt(b, { day: 'numeric', month: 'long' })}` : `${fmt(a, { day: 'numeric', month: 'long' })} to ${fmt(b, { day: 'numeric', month: 'long' })}`;
  $('range').hidden = !calendar();
  const [name, away, ...arrows] = page === 'month' ? [fmt(month, { month: 'long', year: 'numeric' }), month.getMonth() !== t.getMonth() || month.getFullYear() !== t.getFullYear(), 'Previous month', 'Next month'] : [week ? span : 'The next 7 days', week !== 0, 'Earlier days', 'Later days'];
  $('range').replaceChildren(...[h('h2', {}, name), ...arrows.map((label, i) => h('button', { type: 'button', class: 'round', 'aria-label': label, onclick: step(i ? 1 : -1) }, i ? '›' : '‹')), away && link('Back to today', () => show(page)),
  h('div', { class: 'seg', role: 'group', 'aria-label': 'Show' }, [['week', 'Week'], ['month', 'Month']].map(([id, name]) => h('button', { type: 'button', 'aria-pressed': String(page === id), onclick: () => { show(id); $('range').querySelector('[aria-pressed=true]').focus(); } }, name)))].filter(Boolean));
}
function drawHome() {
  if (page === 'settings' && $('feed').firstChild) return; // someone may be typing there
  for (const b of $('nav').querySelectorAll('[data-go]')) b.dataset.go === (page === 'month' ? 'week' : page) ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current');
  $('head').className = { week: 'hero', month: 'hero slim' }[page] || '';
  $('month').hidden = page !== 'month';
  drawNeeds();
  drawRange();
  const say = (...kids) => h('p', { class: 'group empty' }, ...kids);
  const past = () => {
    const days = new Map();
    for (const [t, p] of posts.filter(isOut).map(p => [outOn(p), p]).sort((a, b) => a[0] - b[0])) days.set(key(t), [...(days.get(key(t)) || []), p]);
    return [...days.values()].reverse().map(list => group(outOn(list[0]), list));
  };
  $('head').replaceChildren(...{ week: hero, month: hero, past: () => title('What went out', h('p', {}, h('a', { class: 'link', href: '/log.csv' }, 'Download a list of everything posted'))), accounts: () => title('Your accounts', h('p', {}, 'Tapal posts only to the accounts you connect here.')), settings: () => title('Settings', h('p', {}, 'Every change is kept right away.')) }[page]());
  $('feed').className = page;
  $('feed').replaceChildren(...{
    week: () => Array.from({ length: 7 }, (_, i) => column(at(week + i, 0))),
    month: () => [on(picked).length ? group(picked) : say('Tap a day to see its posts, or a free day to fill it.')],
    past: () => { const list = past(); return list.length ? [best(), ...list].filter(Boolean) : [say('Nothing here yet. Posts show up here as soon as they are out.')]; },
    accounts: accountsPage,
    settings: settingsPage,
  }[page]());
  if (page === 'month') drawMonth();
}
$('nav').onclick = e => { const to = e.target.closest('[data-go]')?.dataset.go; if (to) { show(to); $('head').querySelector('h1').focus({ preventScroll: true }); } };
function drawMonth() {
  const first = new Date(month.getFullYear(), month.getMonth(), 1), start = plus(first, -((first.getDay() + 6) % 7));
  $('month').replaceChildren(
    h('div', { class: 'grid', 'aria-hidden': 'true' }, Array.from({ length: 7 }, (_, i) => h('small', {}, fmt(plus(start, i), { weekday: 'short' })))),
    h('div', { class: 'grid' }, Array.from({ length: 42 }, (_, i) => plus(start, i)).filter((d, i) => i < 35 || plus(start, 35).getMonth() === first.getMonth()).map(d => { const b = dropOn(dayButton(d, () => goDay(d), null, true), d); if (d.getMonth() !== first.getMonth()) b.classList.add('out'); if (same(d, picked)) b.classList.add('picked'); b.setAttribute('aria-pressed', String(same(d, picked))); if (same(d, now())) b.setAttribute('aria-current', 'date'); return b; })));
}
const focusPost = p => { if (page === 'past' && !isOut(p)) page = 'week'; reveal(p.date); (document.querySelector(`[data-id="${p.id}"]`) || document.querySelector(`#d${key(p.date)} [data-idea="${p.idea}"]`) || $('write')).focus(); };
async function move(p, date) {
  if (date < now()) return toast('That time has already passed. Pick a later one.', 'Pick a time', () => mover(p));
  const draft = p.status === 'draft', old = p.date, undo = draft || p.status === 'scheduled';
  try {
    const q = await save({ ...p, date }, { draft });
    focusPost(q);
    const ends = endsNote(q);
    toast(`Moved to ${when(date)}.${ends}`, undo && 'Undo', () => save({ ...q, date: old }, { draft }).then(focusPost, tell), undo || ends ? 12 : 6);
  } catch (e) { tell(e); }
}
