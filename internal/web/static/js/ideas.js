'use strict';
// Ideas: several posts that belong together.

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
    focusPost(near);
    const ends = endsNote(...posts.filter(p => list.some(q => q.id === p.id)));
    toast(`Moved ${list.length} ${list.length === 1 ? 'post' : 'posts'}.${ends}`, back && 'Undo', () => send(Object.fromEntries(list.map(p => [p.id, p.date]))).then(r => apply(r.state), tell), back || ends ? 12 : 6);
  } catch (e) { tell(e); }
}
// A post without the files that were deleted after posting.
const still = media => media.filter(m => !m.gone);
const fresh = p => ({ media: still(p.media), more: p.more.map(x => ({ ...x, media: still(x.media) })), options: files.get(p.options.cover)?.gone ? { ...p.options, cover: undefined } : { ...p.options } });
const lostFiles = p => [p, ...p.more].some(x => still(x.media).length < x.media.length) || files.get(p.options.cover)?.gone;
const LOST = ' Files that were deleted after posting are not in it, so add those again.';
async function copyIdea(id, from, to) {
  if (busy) return;
  busy = true;
  const { name, notes } = ideas.get(id), list = ofIdea(id), lost = list.some(lostFiles);
  try {
    const r = await api('POST', '/ideas', { name, notes, posts: list.map(p => { const f = fresh(p); return { date: shift(p.date, from, to), text: p.text, acc: p.acc, per: p.per, media: f.media.map(m => m.id), more: bare(f.more), alt: p.alt, comment: p.comment, options: f.options }; }) });
    apply(r.state);
    ideaSheet(r.id);
    toast(`Copied ${list.length} ${list.length === 1 ? 'post' : 'posts'} as drafts.${lost ? LOST : ''}`);
  } catch (e) { tell(e); } finally { busy = false; }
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
  const box = h('div', { class: 'days' }), date = h('input', { type: 'date', min: key(now()), max: '2099-12-31', 'aria-label': 'Another date', onblur: () => setTimeout(() => { date.value = key(to); }), /* Safari says what was typed only after this */ onchange: () => { const d = new Date(date.value + 'T00:00'); if (d.getFullYear() > 1999) { to = d; draw(); } } });
  const draw = () => { box.replaceChildren(...Array.from({ length: 14 }, (_, i) => dayButton(at(i, 0), () => { to = at(i, 0); draw(); box.children[i].focus(); }, same(at(i, 0), to)))); if (document.activeElement !== date) date.value = key(to); };
  draw();
  sheet(copying ? 'Copy this idea' : 'Move this idea', h('p', {}, `Pick the day for the first post. ${list.length > 1 ? 'The others keep their distance, and every' : 'The'} post keeps its time.`),
    stay > 0 && h('p', {}, `${stay} ${stay === 1 ? 'post stays where it is, because it has' : 'posts stay where they are, because they have'} already gone out or ${stay === 1 ? 'needs' : 'need'} your attention.`),
    box, h('div', { class: 'time' }, h('label', {}, 'Another day', date)), pill(copying ? 'Copy as drafts' : 'Move', () => (copying ? copyIdea : moveIdea)(id, from, to), 'primary'), cancel());
}
function ideaSheet(id) {
  const idea = ideas.get(id), list = ofIdea(id), drafts = list.filter(p => p.status === 'draft');
  sheet(idea.name,
    h('ul', { class: 'rows' }, list.map(p => h('li', {}, h('button', { type: 'button', 'aria-label': `${p.acc.map(a => ACC[a].name).join(', ')}, ${when(p.date)}, ${TAG[p.status] || 'Scheduled'}`, onclick: closing(() => open(p)) },
      h('span', { class: 'badges' }, p.acc.map(badge)), h('span', {}, h('b', {}, when(p.date)), h('small', {}, [kindFor(p), p.text || p.media[0]?.name].filter(Boolean).join(' · '))),
      p.status === 'draft' && p.date < now() ? h('span', { class: 'tag bad' }, 'Past') : tagOf(p)), h('button', { type: 'button', class: 'round more', 'aria-label': `More for ${p.acc.map(a => ACC[a].name).join(', ')}, ${when(p.date)}`, onclick: () => menu(p) }, '⋯')))),
    idea.notes && h('details', { open: list.some(movable) }, h('summary', {}, 'Before posting'), h('p', { class: 'notes' }, idea.notes)),
    drafts.some(p => p.acc.includes('yt')) && uploadTerms(),
    drafts.length > 0 && pill(drafts.length > 1 ? `Schedule all ${drafts.length} drafts` : 'Schedule the draft', () => scheduleAll(id), 'primary'),
    pill('Edit name and notes', () => editIdea(id)), list.some(movable) && pill('Move to another day', () => ideaDay(id)), pill('Copy to another day', () => ideaDay(id, true)), cancel());
}
// Checks each draft as the composer would. Whatever is not ready stays a draft, with the reason.
// A text that repeats is scheduled all the same, and the user is told.
const uploadTerms = () => { const p = $('c-terms').cloneNode(true); p.removeAttribute('id'); p.hidden = false; return p; }; // YouTube wants this wherever a video is sent off
async function scheduleAll(id) {
  if (busy) return;
  busy = true;
  const left = [], same = [], out = [];
  try {
    for (const p of ofIdea(id).filter(p => p.status === 'draft')) {
      const bad = p.acc.length ? p.acc.map(a => issue(a, p, true)).find(Boolean)?.[0] : 'No place to post is picked.';
      const why = p.date < now() ? 'Its time has already passed.' : bad;
      try { if (why) throw new Error(why); const again = repeats(p), q = await save(p); out.push(q); if (again) same.push([q, again]); } catch (e) { left.push([p, e.message]); }
    }
  } finally { busy = false; }
  const n = out.length, ends = endsNote(...out);
  const done = `Scheduled ${n} ${n === 1 ? 'post' : 'posts'}`;
  if (!left.length && !same.length) { $('sheet').close(); return toast(`${done}.${ends}`, '', null, ends ? 12 : 6); }
  const row = label => ([p, why]) => h('div', { class: 'todo' }, h('strong', {}, `${p.acc.map(a => ACC[a].name).join(', ') || 'No place'}, ${when(p.date)}`), h('p', {}, why), pill(label, closing(() => compose(p, p))));
  sheet(!n ? 'Nothing was scheduled' : left.length ? `Scheduled ${n}. ${left.length} still to fix` : done, ends && h('p', {}, ends.trim()),
    left.map(row('Fix it')), same.length > 0 && h('p', {}, `${same.length === 1 ? 'This one is' : 'These are'} scheduled, but the text repeats:`), same.map(row('Change it')), cancel());
}
