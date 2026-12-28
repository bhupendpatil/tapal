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
    xChoice(p),
    (p.status !== 'published' || badComments(p).length > 0) && didOf([p]) && pill('See how it did', () => howItDid(p)),
    canMove(p) && pill('Move to another day', () => mover(p)), pill('Copy this post', closing(() => duplicate(p))),
    waits(p) && pill('Stop it, and keep it as a draft', closing(() => stop(p))),
    p.status !== 'publishing' && pill('Delete', () => remove(p), 'warn'), cancel());
}
const stop = p => save(p, { draft: true }).then(q => { focusPost(q); toast('Stopped. It is a draft now, and does not go out.'); }, tell);
const seeOn = p => p.acc.filter(id => p.targets[id].url).map(id => h('a', { class: 'pill', href: p.targets[id].url, target: '_blank', rel: 'noopener' }, `Open it on ${ACC[id].name}`));
async function remove(p, sure) {
  const live = p.acc.some(id => sent(p, id) || p.targets[id].status === 'unknown' || partsOut(p, id));
  if (live && !sure) return sheet('Delete this from Tapal?', h('p', {}, 'Only Tapal forgets it. What is already posted stays online. To take that down, open the post there and delete it.', sent(p, 'x') && outAt(p, 'x') > now() && ' X also still posts what waits in its own scheduler. To stop that, delete it on X.'), seeOn(p), pill('Delete from Tapal', () => remove(p, true), 'warn'), cancel());
  $('sheet').close();
  try {
    apply((await api('DELETE', '/posts/' + p.id)).state);
    $('write').focus();
    urgent('Deleted.', !live && 'Undo', () => {
      const back = draft => save({ ...p, id: 0 }, { draft });
      if (p.status !== 'scheduled' || p.date < now()) return back(true).then(focusPost, tell);
      back(false).then(focusPost, e => back(true).then(q => { focusPost(q); toast(`It is back, as a draft. ${e.message}`, '', null, 12); }, tell));
    });
  } catch (e) { tell(e); }
}
const duplicate = p => { compose({ acc: [...p.acc], text: p.text, ...fresh(p), alt: { ...p.alt }, comment: p.comment, per: { ...p.per }, date: plus(p.date < now() ? setDay(p.date, now()) : p.date, 1) }); // the day after, so it is never planned twice at one time
  if (!$('composer').open) return; // no account to write for
  changed(); // kept as a draft, also if it is closed right away
  toast(`This is a copy, for ${when(w.date).replace(/^To/, 'to')}.${lostFiles(p) ? LOST : ''}`);
};
let pickers = 0;
function picker(get, set, days = 14) {
  const box = h('div', { class: 'days' }), time = h('input', { type: 'time', 'aria-label': 'Time', onchange: () => { const [a, b] = time.value.split(':'); if (b) { const d = new Date(get()); d.setHours(a, b); set(d); draw(); } } });
  const date = h('input', { type: 'date', min: key(now()), max: '2099-12-31', 'aria-label': 'Another date', onblur: () => setTimeout(() => { date.value = key(get()); }), /* Safari says what was typed only after this */ onchange: () => { const d = new Date(date.value + 'T' + hm(get())); if (d.getFullYear() > 1999) { set(d); draw(); } } });
  const late = h('p', { id: 'late' + ++pickers, class: 'issue late', role: 'status', hidden: true }, 'That time has already passed. Pick a later one.');
  // While someone types a date, it changes with every key. Writing it back would throw away what they typed.
  const draw = () => { late.hidden = get() >= now(); for (const el of [time, date]) { el.setAttribute('aria-invalid', String(!late.hidden)); late.hidden ? el.removeAttribute('aria-describedby') : el.setAttribute('aria-describedby', late.id); } box.replaceChildren(...Array.from({ length: days }, (_, i) => dayButton(at(i, 0), () => { let d = setDay(get(), at(i, 0)); if (d < now()) d = soon(); set(d); draw(); box.children[i].focus(); }, same(at(i, 0), get())))); if (document.activeElement !== time) time.value = hm(get()); if (document.activeElement !== date) date.value = key(get()); };
  draw();
  return [box, h('div', { class: 'time' }, h('label', {}, 'Time', time), h('label', {}, 'Another day', date)), late];
}
function mover(p) {
  let d = p.date < now() ? soon() : p.date;
  sheet('Move this post', h('p', { class: 'quote' }, p.text), picker(() => d, v => { d = v; }), pill('Move', closing(() => move(p, d)), 'primary'), cancel());
}
const SITE = { fb: 'https://www.facebook.com/', ig: 'https://www.instagram.com/', th: 'https://www.threads.com/', x: 'https://x.com/', li: 'https://www.linkedin.com/feed/', lp: 'https://www.linkedin.com/feed/', yt: 'https://studio.youtube.com/' };
// Asked one place at a time: a post can be on one and missing on another.
function check(p) {
  const id = p.acc.find(a => p.targets[a].status === 'unknown'), where = ACC[id].name, hand = p.targets[id].hand;
  const answer = posted => async () => {
    $('sheet').close();
    try {
      apply((await api('POST', `/posts/${p.id}/resolve`, { account: id, posted, reply: hand && !!withReply(p) })).state);
      const q = posts.find(x => x.id === p.id);
      if (q.status === 'unknown') return check(q);
      if (q.status === 'failed' && !hand) return open(q);
      focusPost(q);
      toast(posted ? 'Marked as posted.' : q.status === 'draft' ? 'Skipped. It is a draft now, and does not go out.' : `Skipped. It does not go out on ${where}.`);
    } catch (e) { tell(e); }
  };
  if (hand) return handOver(p, q => onX(q, answer));
  const part = chains(id) && p.more.length > 0 && `part ${partsOut(p, id) + 1}`;
  sheet(`Is ${part ? part + ' of ' : ''}this post on ${where}?`, shown({ ...p, acc: [id] }), h('p', {}, id === 'yt' && !/^No clear answer/.test(p.targets[id].error) ? p.targets[id].error : `Tapal sent it, but got no clear answer. Look on ${where} first, so it is not posted twice.`),
    p.targets[id].checking && h('p', {}, 'Tapal is looking too, so you can also wait a few minutes.'),
    h('a', { class: 'pill primary', href: SITE[id], target: '_blank', rel: 'noopener' }, `Open ${where}`), pill('Yes, it is there', answer(true)), pill('No, it is not there', answer(false)), cancel());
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
// Everything shares one clipboard, so a slow copy must never land after a newer one.
// Gives true once copied, false if that failed, and null if a newer copy took over.
let copyTurn = 0, stopCopy = () => {}, lastCopy = Promise.resolve();
async function copy(win, type, make) {
  const my = ++copyTurn, before = Promise.race([lastCopy, new Promise(go => setTimeout(go, 2000))]); // a closed window may never answer
  stopCopy();
  const made = new Promise((yes, no) => { stopCopy = no; before.then(make).then(yes, no); });
  made.catch(() => {});
  const wrote = (async () => win.navigator.clipboard.write([new win.ClipboardItem({ [type]: made })]))(); // at once, while the click counts
  lastCopy = wrote.catch(() => {});
  const ok = await wrote.then(() => true, () => false);
  return my === copyTurn ? ok : null;
}
const copyWords = (text, win = window) => copy(win, 'text/plain', () => new Blob([text], { type: 'text/plain' }));
const copyText = async (text, what = 'It') => { const ok = await copyWords(text); if (ok !== null) toast(ok ? `${what} is copied. Now paste it on X.` : 'Your browser did not copy it. Select the text and copy it yourself.'); };
function checkComment(p, id) {
  const answer = there => async () => {
    $('sheet').close();
    try { apply((await api('POST', `/posts/${p.id}/comment`, { account: id, there })).state); focusPost(p); toast(there ? 'Marked as done.' : 'Adding the comment…'); } catch (e) { tell(e); }
  };
  if (handReply(p, id)) return sheet('Add your first reply on X', shown({ ...p, acc: [id] }), h('p', {}, 'X has posted this by now. Copy your reply, open your post on X and paste it there.'),
    pill('Copy the reply', () => copyText(p.comment, 'Your reply'), 'primary'), h('a', { class: 'pill', href: 'https://x.com/home', target: '_blank', rel: 'noopener' }, 'Open X'), pill('I added it', answer(true)), pill('Skip it', answer(true)), cancel());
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
  if (p.status === 'published') return sheet(ahead(p) ? 'Scheduled on X' : 'Posted', shown(p), h('p', {}, ahead(p) ? `X posts it ${when(p.date)}. To change or stop it, do that on X too.` : `Went out ${when(p.date)} on ${which(p, 'published')}.`), results(p), p.acc.filter(id => p.targets[id].error).map(id => h('p', {}, `${ACC[id].name}: ${p.targets[id].error}`)), p.acc.filter(id => p.targets[id].url).map(id => h('p', {}, h('a', { class: 'link', href: p.targets[id].url, target: '_blank', rel: 'noopener' }, `See it on ${ACC[id].name}`))), pill('Use it again', closing(() => duplicate(p)), 'primary'), cancel());
  compose(p, p);
}
