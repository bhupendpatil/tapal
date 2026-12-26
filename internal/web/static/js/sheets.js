'use strict';
// The small windows: menu, move, delete, and checking on a post.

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
    early(p) && pill('Schedule it on X', () => planOnX(p)),
    canMove(p) && pill('Move to another day', () => mover(p)), pill('Duplicate', closing(() => duplicate(p))),
    p.status !== 'publishing' && pill('Delete', () => remove(p)), cancel());
}
async function remove(p, sure) {
  const live = p.acc.some(id => sent(p, id) || p.targets[id].status === 'unknown' || partsOut(p, id));
  if (live && !sure) return sheet('Delete this from Tapal?', h('p', {}, 'Only Tapal forgets it. Anything already posted stays online.'), pill('Delete from Tapal', () => remove(p, true), 'primary'), cancel());
  $('sheet').close();
  try {
    apply((await api('DELETE', '/posts/' + p.id)).state);
    $('write').focus();
    toast('Deleted.', !live && 'Undo', () => {
      const back = draft => save({ ...p, id: 0 }, { draft });
      if (p.status !== 'scheduled' || p.date < now()) return back(true).then(focusPost, tell);
      back(false).then(focusPost, e => back(true).then(q => { focusPost(q); toast(`It is back, as a draft. ${e.message}`, '', null, 12); }, tell));
    });
  } catch (e) { tell(e); }
}
const duplicate = p => compose({ acc: [...p.acc], text: p.text, media: [...p.media], more: p.more, alt: { ...p.alt }, comment: p.comment, options: { ...p.options }, per: { ...p.per }, date: slot(at(1, 9)) });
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
  const id = p.acc.find(a => p.targets[a].status === 'unknown'), where = ACC[id].name, hand = p.targets[id].hand;
  const answer = posted => async () => {
    $('sheet').close();
    try {
      apply((await api('POST', `/posts/${p.id}/resolve`, { account: id, posted })).state);
      const q = posts.find(x => x.id === p.id);
      if (q.status === 'unknown') return check(q);
      if (q.status === 'failed' && !hand) return open(q);
      focusPost(q);
      toast(posted ? 'Marked as posted.' : 'Skipped. You can still schedule it again.');
    } catch (e) { tell(e); }
  };
  if (hand) return onX(p, answer);
  const part = chains(id) && p.more.length > 0 && `part ${partsOut(p, id) + 1}`;
  sheet(`Is ${part ? part + ' of ' : ''}this post on ${where}?`, shown({ ...p, acc: [id] }), h('p', {}, `Tapal sent it, but got no clear answer. Look on ${where} first, so it is not posted twice.`),
    p.targets[id].checking && h('p', {}, 'Tapal is looking too, so you can also wait a few minutes.'),
    pill('Yes, it is there', answer(true), 'primary'), pill('No, it is not there', answer(false)), cancel());
}
// X by hand: at the planned time, or before it with the scheduler that x.com has itself.
const early = p => ACC.x.hand && p.status !== 'draft' && p.date > now() && p.targets.x?.status === 'scheduled';
const nextForX = () => posts.filter(early).sort((a, b) => a.date - b.date)[0];
async function planOnX(p) {
  onX(p, () => async () => {
    try {
      apply((await api('POST', `/posts/${p.id}/resolve`, { account: 'x', posted: true })).state);
      const next = nextForX();
      if (next) { planOnX(next); return toast('Done. Here is the next one.'); }
      $('sheet').close();
      toast('Done. X posts it by itself.');
    } catch (e) { tell(e); }
  }, true);
}
async function asPNG(url) {
  const blob = await (await fetch(url)).blob();
  if (blob.type === 'image/png') return blob;
  const pic = await createImageBitmap(blob), c = h('canvas', { width: pic.width, height: pic.height });
  c.getContext('2d').drawImage(pic, 0, 0);
  return new Promise(done => c.toBlob(done, 'image/png')); // the only kind that browsers copy
}
const stills = p => navigator.clipboard?.write ? p.media.filter(m => !m.gone && m.kind === 'image' && !/\.gif$/.test(m.url)) : [];
const intent = p => 'https://x.com/intent/tweet?text=' + encodeURIComponent(textOf('x', p));
// Copies the first picture and opens X. A browser lets a page do both only shortly after a click, so a slow picture is not waited for.
async function goToX(p) {
  const m = stills(p)[0];
  if (m) await Promise.race([copyPicture(m), new Promise(done => setTimeout(done, 2500))]);
  h('a', { href: intent(p), target: '_blank', rel: 'noopener' }).click(); // window.open is our own open() here
}
// After "Post now". Whoever closes this finds the post as "Post it now".
function postOnX(p) {
  onX(p, () => async () => {
    try { apply((await api('POST', `/posts/${p.id}/resolve`, { account: 'x', posted: true })).state); $('sheet').close(); toast('Marked as posted.'); } catch (e) { tell(e); }
  }, false, false);
  goToX(p);
}
const copyPicture = async m => { try { await navigator.clipboard.write([new ClipboardItem({ 'image/png': asPNG(m.url) })]); toast('Copied. Now paste it on X.'); } catch { toast('Your browser did not copy it. Save the file instead.'); } };
function onX(p, answer, ahead, skip = !ahead) {
  const all = p.media.filter(m => !m.gone), many = all.length > 1, still = stills(p);
  sheet(ahead ? 'Schedule this on X' : 'Post this on X', shown({ ...p, acc: ['x'] }),
    h('p', {}, `1. Open X. Your text is filled in already${still.length ? `, and ${still.length > 1 ? 'the first picture' : 'the picture'} is copied` : ''}.`),
    h('a', { class: 'pill primary', href: intent(p), target: '_blank', rel: 'noopener', onclick: e => { if (still.length) { e.preventDefault(); goToX(p); } } }, 'Open X'),
    all.length > 0 && [h('p', {}, still.length ? `2. Paste the picture into the post on X, with Cmd+V or Ctrl+V.${many ? ' Then copy the next one here.' : ''}` : `2. Save ${many ? 'the files' : 'the file'} here, and add ${many ? 'them' : 'it'} on X.`),
      still.map((m, i) => pill(still.length > 1 ? `Copy picture ${i + 1}` : 'Copy the picture again', () => copyPicture(m))),
      h('p', {}, still.length ? 'Or save: ' : '', all.map((m, i) => [i ? ' · ' : '', h('a', { class: 'link', href: m.url, download: m.name }, m.name)]).flat())].flat(),
    ahead ? h('p', {}, `${all.length ? 3 : 2}. On X, choose the calendar icon and set the time to `, h('b', {}, when(p.date)), '. X starts with a time of its own, which Tapal cannot change. Then schedule it.')
      : p.comment ? [h('p', {}, `${all.length ? 3 : 2}. For your first reply, choose + next to Post on X, and paste it there: `, h('q', {}, p.comment)), pill('Copy the reply', () => copyText(p.comment)), h('p', {}, `${all.length ? 4 : 3}. Post both together.`)]
      : h('p', {}, `${all.length ? 3 : 2}. Press Post there.`),
    ahead && p.comment && h('p', {}, 'Your first reply has to wait until the post is out. Tapal keeps it ready, and tells you when: ', h('q', {}, p.comment)),
    (p.options.replies || p.options.ai || p.options.paid) && h('p', {}, 'Who can reply and labels do not go along. Set them on X.'),
    h('p', {}, 'Done? Then tell Tapal:'), pill(ahead ? 'I scheduled it on X' : 'I posted it', answer(true)), skip && pill('Skip this one', answer(false)), cancel());
}
// A chain that stopped after some of its parts.
function stopped(p) {
  const id = begun(p), t = p.targets[id], n = partsOut(p, id);
  sheet(`${n} of ${p.more.length + 1} parts are out`, shown({ ...p, acc: [id] }), h('p', {}, `The first ${n === 1 ? 'part is' : `${n} parts are`} on ${ACC[id].name}, and never sent again. ${t.error}`),
    t.url && h('p', {}, h('a', { class: 'link', href: t.url, target: '_blank', rel: 'noopener' }, `See it on ${ACC[id].name}`)),
    !/no link/.test(t.error) && pill('Fix it and send the rest', closing(() => compose(p, p)), 'primary'),
    pill('Leave it like this', async () => {
      $('sheet').close();
      try { apply((await api('POST', `/posts/${p.id}/resolve`, { account: id, posted: true })).state); focusPost(p); toast('Done. The rest is not sent.'); } catch (e) { tell(e); }
    }), cancel());
}
const handReply = (p, id) => id === 'x' && p.targets.x.comment === 'unknown' && !p.targets.x.url;
const copyText = async text => { try { await navigator.clipboard.writeText(text); toast('Copied. Now paste it on X.'); } catch { toast('Your browser did not copy it. Select the text and copy it yourself.'); } };
function checkComment(p, id) {
  const answer = there => async () => {
    $('sheet').close();
    try { apply((await api('POST', `/posts/${p.id}/comment`, { account: id, there })).state); focusPost(p); toast(there ? 'Marked as done.' : 'Adding the comment…'); } catch (e) { tell(e); }
  };
  if (handReply(p, id)) return sheet('Add your first reply on X', shown({ ...p, acc: [id] }), h('p', {}, 'X has posted this by now. Copy your reply, open your post on X and paste it there.'),
    pill('Copy the reply', () => copyText(p.comment), 'primary'), h('a', { class: 'pill', href: 'https://x.com/home', target: '_blank', rel: 'noopener' }, 'Open X'), pill('I added it', answer(true)), pill('Skip it', answer(true)), cancel());
  const unsure = p.targets[id].comment === 'unknown';
  sheet(unsure ? `Is your comment on ${ACC[id].name}?` : 'The first comment is missing', shown({ ...p, acc: [id] }),
    h('p', {}, `Your post is on ${ACC[id].name}. ${p.targets[id].commentError}`), unsure && h('p', {}, 'Look there first, so it is not added twice.'),
    pill(unsure ? 'No, add it' : 'Try again', answer(false), 'primary'), pill(unsure ? 'Yes, it is there' : 'I added it myself', answer(true)), cancel());
}
function open(p) {
  if (p.status === 'published' && badComments(p).length) return checkComment(p, badComments(p)[0]);
  if (p.status === 'unknown') return check(p);
  if (halfway(p)) return stopped(p);
  if (p.status === 'publishing') return toast('This post is being sent right now.');
  if (p.status === 'published') return sheet(ahead(p) ? 'Scheduled on X' : 'Posted', shown(p), h('p', {}, ahead(p) ? `X posts it ${when(p.date)}. To change or stop it, do that on X too.` : `Went out ${when(p.date)} on ${which(p, 'published')}.`), p.acc.filter(id => p.targets[id].error).map(id => h('p', {}, `${ACC[id].name}: ${p.targets[id].error}`)), p.acc.filter(id => p.targets[id].url).map(id => h('p', {}, h('a', { class: 'link', href: p.targets[id].url, target: '_blank', rel: 'noopener' }, `See it on ${ACC[id].name}`))), pill('Use it again', closing(() => duplicate(p)), 'primary'), cancel());
  compose(p, p);
}
$('fix').onclick = () => sheet('To fix', todo().map(([t, d, l, run]) => h('div', { class: 'todo' }, h('strong', {}, t), h('p', { class: 'quote' }, d), pill(l, run))), cancel());
