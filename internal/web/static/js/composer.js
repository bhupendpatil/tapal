'use strict';
// The window for writing a post.

let w = null, orig = null, uploads = 0, busy = false, saveTimer, queue = Promise.resolve(), view = null, tried = false, finished = false, dirty = false, commenting = false, edits = 0;

// Narrow windows show writing or preview, one at a time. Wide ones show both.
function mode(m) {
  $('composer').dataset.mode = m;
  for (const b of $('c-mode').children) b.setAttribute('aria-pressed', String(b.dataset.mode === m));
}
$('c-mode').onclick = e => { if (e.target.dataset.mode) { mode(e.target.dataset.mode); $('composer').scrollTop = 0; } };
function compose(from = {}, post = null) {
  if (!post && !offered().length) return toast('Connect an account first.', 'Open Settings', settings);
  orig = post;
  w = { id: post?.id, revision: post?.revision, acc: post ? from.acc.filter(id => !sent(post, id)) : picks(from.acc || lastAcc), text: from.text || '', per: { ...from.per }, media: [...(from.media || [])], alt: { ...from.alt }, comment: from.comment || '', idea: from.idea, options: { ...from.options }, date: from.date > now() ? from.date : !from.date && nextUsual() || soon() };
  if (w.acc.length === 1 && w.acc[0] in w.per) { w.text = w.per[w.acc[0]]; w.per = {}; }
  view = w.acc[0]; tried = finished = dirty = false; commenting = !!w.comment;
  $('c-more').open = !!(w.options.connections || w.options.noReposts);
  $('c-meta').open = !!(w.options.reelsOnly || w.options.ai || w.options.paid || w.options.replies);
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
  edits++;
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

function autosave(mine = w) {
  clearTimeout(saveTimer);
  return queue = queue.then(async () => {
    let note = '', saved = !mine.done;
    const n = edits;
    if (!mine.done && (mine.id || !blank(mine))) {
      try { const p = await save(mine, { draft: true }); mine.id = p.id; mine.revision = p.revision; if (w === mine) orig = p; note = 'Draft saved'; } catch (e) { saved = false; note = 'Not saved. ' + e.message; }
    }
    if (w === mine && n === edits) $('c-saved').textContent = note; // a newer change has its own save coming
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
  $('c-acc').replaceChildren(...Object.entries(ACC).filter(([id]) => offered().includes(id) || w.acc.includes(id) || orig?.acc.includes(id)).map(([id, a]) => { const bad = w.acc.includes(id) && issue(id), had = orig && sent(orig, id); return h('button', { type: 'button', class: 'acc', disabled: had, 'data-p': id, 'data-acc': id, 'aria-pressed': String(w.acc.includes(id)), 'aria-label': a.name + (had ? ', already posted' : bad ? ', needs a fix' : ''), onclick: () => toggle(id) }, h('span', {}, had ? '✓' : a.mark), had ? `${a.name}: posted` : a.name, bad && h('b', {}, '!')); }));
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
const META = [['c-feed', 'reelsOnly'], ['c-ai', 'ai'], ['c-paid', 'paid']];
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
  $('c-cover-box').hidden = !(video && w.acc.some(covers));
  $('c-more').hidden = !w.acc.some(linked);
  $('c-sees-box').hidden = !w.acc.includes('li');
  $('c-sees').value = o.connections ? '1' : '';
  $('c-reposts').value = o.noReposts ? '1' : '';
  const ig = w.acc.includes('ig'), fb = w.acc.includes('fb'), fbAI = fb && takesAI('fb', o, w.media), th = w.acc.includes('th');
  $('c-meta').hidden = !(ig || th || fbAI);
  $('c-meta').querySelector('summary').textContent = `More ${new Intl.ListFormat('en').format([ig && 'Instagram', th && 'Threads', fbAI && 'Facebook'].filter(Boolean))} options`;
  $('c-feed-box').hidden = !(ig && video && w.media.length === 1 && o.kind !== 'story');
  $('c-paid-box').hidden = !ig;
  $('c-replies-box').hidden = !th;
  $('c-replies').value = o.replies || '';
  $('c-ai-note').hidden = !(o.ai && fb && !fbAI);
  for (const [id, k] of META) $(id).value = o[k] ? '1' : '';
  $('c-cover').replaceChildren(...(cover ? [pic(cover), link('Remove cover', () => { delete o.cover; changed(); $('c-cover').querySelector('button').focus(); })] : [link('+ Video cover', () => $('c-cover-file').click())]));
}
$('c-replies').onchange = e => { w.options.replies = e.target.value; changed(); };
$('c-kind').onchange = e => { w.options.kind = e.target.value; changed(); };
$('c-photos').onchange = e => { w.options.carousel = !!e.target.value; if (w.options.carousel) w.options.title ||= w.text.trim().split('\n')[0].slice(0, 100); changed(); };
for (const [id, k] of [['c-sees', 'connections'], ['c-reposts', 'noReposts'], ...META]) $(id).onchange = e => { w.options[k] = !!e.target.value; changed(); };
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
$('composer').querySelector('form').onsubmit = async e => { e.preventDefault(); if (!ready(true)) return; const p = await commit(); if (!p) return;
  const ends = p.acc.find(id => ACC[id].expires && ACC[id].expires < p.date);
  toast(`Scheduled for ${when(p.date)}.` + (ends ? ` Your ${ACC[ends].name} login ends before that, so connect again in Settings in time.` : ''), '', null, ends ? 12 : 6);
};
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
    // Saving again for nothing would make the post look changed to someone who opens it right away.
    const ok = $('c-saved').textContent === 'Draft saved' || await autosave(kept);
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
document.addEventListener('drop', e => { if (hasFiles(e)) { e.preventDefault(); if (!$('composer').open) compose(); if ($('composer').open) add(e.dataTransfer.files); } });
