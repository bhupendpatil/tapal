'use strict';
// The window for writing a post.

let w = null, orig = null, uploads = 0, busy = false, saveTimer, queue = Promise.resolve(), view = null, tried = false, finished = false, dirty = false, commenting = false, edits = 0, untimed = false; // untimed: nobody picked a time yet, so it follows the usual times of the places

// Narrow windows show writing or preview, one at a time. Wide ones show both.
function mode(m) {
  $('composer').dataset.mode = m;
  for (const b of $('c-mode').children) b.setAttribute('aria-pressed', String(b.dataset.mode === m));
}
$('c-mode').onclick = e => { if (e.target.dataset.mode) { mode(e.target.dataset.mode); $('composer').scrollTop = 0; } };
// A new post asks one question at a time. Step 0 shows everything at once.
let step = 0;
const wantsAll = () => { try { return localStorage.getItem('all') === '1'; } catch { return false; } }; // storage can be blocked
function goStep(n) {
  step = n;
  $('composer').dataset.step = n;
  for (const b of $('c-steps').querySelectorAll('button')) b.dataset.step === String(n) ? b.setAttribute('aria-current', 'step') : b.removeAttribute('aria-current');
  $('c-all').textContent = n ? 'Show everything at once' : 'One step at a time';
  $('composer').scrollTop = 0;
  drawPlan();
}
const stageFocus = () => ({ 1: $('c-acc').querySelector('button'), 2: $('c-text').disabled ? $('c-part') : $('c-text'), 3: $('c-when').querySelector('[aria-pressed=true]') || $('c-when').querySelector('input') })[step || 2]?.focus();
function next() {
  if (step === 1 && !w.acc.length) return toast('Pick at least one place first.', '', null, 3);
  if (step === 2 && !ready(false)) return;
  tried = false;
  goStep(step + 1);
  draw();
  mode('write');
  stageFocus();
}
$('c-next').onclick = next;
$('c-back').onclick = () => { goStep(step - 1); mode('write'); stageFocus(); };
$('c-steps').onclick = e => { const n = e.target.closest('button')?.dataset.step; if (n) { goStep(+n); mode('write'); stageFocus(); } };
$('c-all').onclick = () => { const all = step > 0; try { localStorage.setItem('all', all ? '1' : ''); } catch { /* then it is asked again next time */ } goStep(all ? 0 : 1); stageFocus(); };
function compose(from = {}, post = null) {
  if (!post && !offered().length) return toast('Connect an account first.', 'Open Accounts', settings);
  orig = post;
  w = { id: post?.id, revision: post?.revision, acc: post ? from.acc.filter(id => !sent(post, id)) : from.acc ? from.acc.filter(id => offered().includes(id)) : picks(lastAcc), text: from.text || '', per: { ...from.per }, media: [...(from.media || [])], more: (from.more || []).map(p => ({ text: p.text, media: [...p.media] })), alt: { ...from.alt }, comment: from.comment || '', idea: from.idea, options: structuredClone(from.options || {}), date: from.date > now() ? from.date : !from.date ? nextUsual() || nine() : soon() };
  untimed = !post && !from.date;
  if (w.acc.length === 1 && w.acc[0] in w.per) { w.text = w.per[w.acc[0]]; w.per = {}; }
  view = w.acc[0]; tried = finished = dirty = false; commenting = !!w.comment;
  const notes = ideas.get(w.idea)?.notes;
  $('c-notes').hidden = !notes;
  $('c-notes').open = true;
  $('c-notes').querySelector('p').textContent = notes || '';
  const stuck = post && post.acc.find(id => ['failed', 'missed'].includes(post.targets[id].status));
  $('c-why').hidden = !stuck;
  if (stuck) $('c-why').replaceChildren(h('b', {}, `This did not go out on ${which(post, post.targets[stuck].status)}. `), `${post.targets[stuck].error} Change what is needed, then schedule it again.`);
  $('c-saved').textContent = drafting() ? 'Nothing goes out until you say so.' : '';
  drawWhen();
  mode('write');
  goStep(post || from.text || wantsAll() ? 0 : 1);
  draw();
  $('c-extra').open = extras() > 0;
  if (!$('composer').open) $('composer').showModal();
  if (!history.state?.writing) history.pushState({ writing: true }, ''); // so that Back closes this window, and not Tapal
  $('composer').scrollTop = 0;
  begun(orig) ? ($('part-' + (partsOut(orig, begun(orig)) - 1)) || $('c-part')).focus() : stageFocus();
}
const asks = p => !!p && [p.question || '', ...p.choices].some(t => t.trim()); // whether anything of a poll is written
const blank = v => !v.text.trim() && !v.options.link && !asks(v.options.poll) && !v.options.people?.length && !v.options.collaborators?.length && !v.options.title?.trim() && !v.options.topic?.trim() && !v.more.some(p => p.text.trim() || p.media.length) && !v.comment.trim() && !v.media.length && !Object.values(v.per).some(Boolean);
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
  $('c-when').replaceChildren(h('legend', {}, h('i', {}, '3'), 'When should it go out?'), ...picker(() => w.date, d => { w.date = d; untimed = false; changed(); }, 7), h('p', { id: 'c-usual' }));
}
// x.com lists only these times, so any other has to be typed there.
function quarter() {
  const t = new Date(Math.ceil(w.date / 9e5) * 9e5);
  return link(`Easier to schedule on X: ${clock(t)}`, () => { w.date = t; untimed = false; drawWhen(); changed(); $('c-when').querySelector('input').focus(); });
}
// One tap to the usual time of each picked place, on the day that is picked.
function drawUsual() {
  const times = new Map();
  for (const id of w.acc) { const t = usualOn(id, key(w.date)); if (t && t > now() && hm(t) !== hm(w.date)) times.set(+t, [...(times.get(+t) || []), ACC[id].name]); }
  $('c-usual').replaceChildren(...[...times].map(([t, names]) => link(`Usual for ${new Intl.ListFormat('en').format(names)}: ${clock(new Date(t))}`, () => { w.date = new Date(t); untimed = false; drawWhen(); changed(); $('c-when').querySelector('input').focus(); })),
    ...(ACC.x?.hand && w.acc.includes('x') && !w.more.length && w.date.getMinutes() % 15 ? [quarter()] : []),
    ...(awayOn(w.date) ? [h('span', {}, `Shown in this computer's time zone. In ${place(zone)} it is ${w.date.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit', timeZone: zone })}.`)] : []));
}

function autosave(mine = w) {
  clearTimeout(saveTimer);
  return queue = queue.then(async () => {
    let note = '', saved = !mine.done;
    const n = edits;
    if (!mine.done && (mine.id || !blank(mine))) {
      const keep = async () => { const p = await save(mine, { draft: true }); mine.id = p.id; mine.revision = p.revision; if (w === mine) orig = p; note = 'Draft saved'; };
      try {
        await keep().catch(e => { // deleted in another window, but someone is still writing here
          if (!mine.id || !/no longer exists/.test(e.message)) throw e;
          mine.id = mine.revision = 0;
          return keep();
        });
      } catch (e) { saved = false; note = 'Not saved. ' + e.message; }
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
function reorder(v, i, to) {
  v.media.splice(to, 0, ...v.media.splice(i, 1));
  changed();
}
const shelf = v => v === w ? $('c-media') : $('c-parts').children[w.more.indexOf(v)].querySelector('ul');
const sortable = (v, i) => v.media.length < 2 ? {} : {
  draggable: 'true',
  ondragstart: e => { lifted = { v, i }; e.dataTransfer.setData('text/x-tapal', ''); e.dataTransfer.effectAllowed = 'move'; e.currentTarget.classList.add('dragging'); },
  ondragend: e => { lifted = null; e.currentTarget.classList.remove('dragging'); },
  ondragover: e => { if (lifted?.v === v) { e.preventDefault(); e.currentTarget.classList.add('over'); } },
  ondragleave: e => { if (!e.currentTarget.contains(e.relatedTarget)) e.currentTarget.classList.remove('over'); },
  ondrop: e => { if (lifted?.v !== v) return; e.preventDefault(); const from = lifted.i; lifted = null; if (from !== i) reorder(v, from, i); else e.currentTarget.classList.remove('over'); },
};
function nudge(v, m, i, by) {
  return h('button', { type: 'button', disabled: !v.media[i + by], 'aria-label': `Move ${m.name} ${by < 0 ? 'earlier' : 'later'}, now ${i + 1} of ${v.media.length}`, onclick: () => {
    reorder(v, i, i + by);
    const [back, , on] = shelf(v).children[i + by].querySelector('.order').children, same = by < 0 ? back : on;
    (same.disabled ? by < 0 ? on : back : same).focus();
  } }, by < 0 ? '‹' : '›');
}
// The files of the post, or of one part. Those that are out can only be looked at.
const thumbs = (v, fixed) => v.media.map((m, i) => h('li', fixed ? {} : sortable(v, i), pic(m),
  !fixed && [m.kind === 'image' && h('button', { type: 'button', class: 'alt', 'data-alt': m.id, 'aria-label': `${altOf(w, m) ? 'Edit' : 'Add'} alt text for ${m.name}`, onclick: () => describe(m) }, altOf(w, m) ? '✓ Alt text' : '+ Alt text'),
    h('button', { type: 'button', class: 'round', 'aria-label': `Remove ${m.name}`, onclick: () => { v.media.splice(i, 1); changed(); (v === w ? $('c-add') : shelf(v).parentElement.querySelector('.part-add')).focus(); } }, '✕'),
    v.media.length > 1 && h('div', { class: 'order' }, nudge(v, m, i, -1), h('span', { 'aria-hidden': 'true' }, i + 1), nudge(v, m, i, 1))]));

/* A poll, and the preview of a link. */
// Takes options away, and can bring them back.
function drop(said, ...keys) {
  const mine = w, was = Object.fromEntries(keys.filter(k => k in w.options).map(k => [k, w.options[k]]));
  for (const k of keys) delete w.options[k];
  changed();
  $('c-add').focus();
  toast(said, 'Undo', () => { if (w === mine && $('composer').open) { Object.assign(w.options, was); changed(); } });
}
// The title and picture of the link go with it, unless something else uses them.
const dropLink = () => drop('The link preview is removed.', 'link', ...(w.media.some(m => m.kind === 'video') ? [] : ['cover']), ...(w.acc.includes('yt') || w.options.carousel || w.media.some(m => m.kind === 'pdf') ? [] : ['title']));
const dropPoll = () => drop('The poll is removed.', 'poll');
const addChoice = () => { w.options.poll.choices.push(''); changed(); $('c-choice-' + (w.options.poll.choices.length - 1)).focus(); };
function pollBox(poll, li, th) {
  const say = (id, label, set) => h('input', { id, 'aria-label': label, placeholder: label, oninput: e => { set(e.target.value); changed(); } });
  return [h('div', { class: 'part-top' }, 'Poll', h('button', { type: 'button', class: 'round', 'aria-label': 'Remove the poll', onclick: dropPoll }, '✕')),
    li && say('c-question', 'Question on LinkedIn', t => { w.options.poll.question = t; }),
    ...poll.choices.map((_, i) => h('div', { class: 'choice' }, say('c-choice-' + i, `Choice ${i + 1}`, t => { w.options.poll.choices[i] = t; }),
      poll.choices.length > 2 && h('button', { type: 'button', class: 'round', 'aria-label': `Remove choice ${i + 1}`, onclick: () => { w.options.poll.choices.splice(i, 1); changed(); $('c-choice-' + Math.max(0, i - 1)).focus(); } }, '✕'))),
    poll.choices.length < 4 && link('+ Add a choice', addChoice),
    li && h('label', {}, 'How long on LinkedIn', h('select', { id: 'c-days', onchange: e => { w.options.poll.days = +e.target.value; changed(); } }, Object.entries(DAYS).map(([n, name]) => h('option', { value: n }, name)))),
    th && h('p', {}, 'On Threads, your text above is the question, and the poll runs for a day.')].filter(Boolean);
}
function drawPoll(out) {
  const box = $('c-poll'), { poll } = w.options, li = w.acc.some(linked), th = w.acc.includes('th'), key = poll ? `${poll.choices.length} ${li} ${th}` : '';
  $('c-poll-add').hidden = !!poll || out > 0 || w.media.length > 0 || !w.acc.some(id => id in POLL);
  box.hidden = !poll || out > 0;
  // The fields stay while someone types in them.
  if (box.dataset.key !== key) { box.dataset.key = key; box.replaceChildren(...(poll ? pollBox(poll, li, th) : [])); }
  if (!poll) return;
  for (const [id, now] of [['c-question', poll.question || ''], ['c-days', String(poll.days)], ...poll.choices.map((c, i) => ['c-choice-' + i, c])]) if ($(id) && $(id).value !== now) $(id).value = now;
}
$('c-poll-add').onclick = () => { w.options.poll = { choices: ['', ''], days: 3 }; changed(); $('c-poll').querySelector('input').focus(); };
// The web address in the text that could be shown as a preview.
function offer() {
  const id = w.acc.find(id => takesLink(id) && kindOf(id, w.options) !== 'Story'), found = id && !w.media.length && !w.options.link && !w.options.poll && linkIn(textOf(id));
  return found && hostOf(found) ? found : '';
}
function drawLink(out) {
  const o = w.options, on = w.acc.some(takesLink) && !!o.link, found = !out && offer();
  $('c-link-add').hidden = !found;
  $('c-link-add').textContent = found ? `Show a preview of ${hostOf(found)}` : '';
  $('c-link-box').hidden = !w.acc.some(takesLink) || !o.link && (w.media.length > 0 || out > 0);
  if (document.activeElement !== $('c-link') && $('c-link').value !== (o.link || '')) $('c-link').value = o.link || '';
  $('c-link-on').hidden = !on;
  if (!$('c-link-on').firstChild) $('c-link-on').append(h('span', {}), link('Remove', dropLink));
  $('c-link-on').firstChild.textContent = `Preview of ${hostOf(o.link) || 'your link'}`;
}
$('c-link-add').onclick = () => {
  w.options.link = offer();
  const id = w.acc.find(linked);
  if (id) w.options.title ||= textOf(id).trim().split('\n')[0].replace(LINK, '').trim().slice(0, 100);
  changed();
  (id ? $('c-title') : $('c-link-on').querySelector('button')).focus();
};
$('c-link').oninput = e => { w.options.link = whole(e.target.value.trim()); changed(); };
$('c-link').onchange = e => { e.target.value = w.options.link || ''; };
// Names on Instagram, with or without the @.
const namesIn = text => [...new Set(text.split(/[\s,;]+/).map(n => n.replace(/^@+/, '')).filter(Boolean))];
for (const k of ['people', 'collaborators']) $('c-' + k).oninput = e => { w.options[k] = namesIn(e.target.value); changed(); };
function drawPeople() {
  const o = w.options, ig = w.acc.includes('ig');
  for (const k of ['people', 'collaborators']) if (String(namesIn($('c-' + k).value)) !== String(o[k] || [])) $('c-' + k).value = (o[k] || []).map(n => '@' + n).join(', ');
  $('c-people-box').hidden = !ig;
  $('c-collaborators-box').hidden = !ig || o.kind === 'story' && !o.collaborators?.length;
  $('c-collaborators-note').hidden = !ig || !o.collaborators?.length;
}
let playlists = null, askedLists = false; // the user's own on YouTube, once they are known
function drawPlaylists() {
  const mine = w.options.playlist || '', all = playlists || [], el = $('c-playlist');
  if (!askedLists && live && w.acc.includes('yt') && ACC.yt.expires > Date.now()) {
    askedLists = true;
    api('GET', '/youtube/playlists').then(r => { playlists = r.playlists || []; if ($('composer').open) drawOptions(); }, () => {}); // a video goes out without one too
  }
  $('c-playlist-box').hidden = !all.length && !mine;
  const list = [['', 'None'], ...all.map(l => [l.id, l.name]), ...(mine && !all.some(l => l.id === mine) ? [[mine, playlists ? 'One that is not in your list any more' : 'The one you picked before']] : [])], key = JSON.stringify(list);
  if (el.dataset.key !== key) { el.dataset.key = key; el.replaceChildren(...list.map(([id, name]) => h('option', { value: id }, name))); }
  el.value = mine;
}
$('c-playlist').onchange = e => { w.options.playlist = e.target.value; changed(); };

/* Chains: the parts after the first. */
let into = null; // the part that the next picked file is for
function partBox(i, fixed) {
  const n = i + 2;
  return h('section', { class: 'part', 'data-part': i, 'aria-label': `Part ${n}` },
    h('div', { class: 'part-top' }, h('label', { for: 'part-' + i }, `Part ${n}`), fixed ? h('span', { class: 'tag' }, 'Already out') : h('button', { type: 'button', class: 'round', 'aria-label': `Remove part ${n}`, onclick: () => removePart(i) }, '✕')),
    h('textarea', { id: 'part-' + i, disabled: fixed, placeholder: 'What comes next?', oninput: e => { w.more[i].text = e.target.value; changed(); } }),
    h('ul', { class: 'files', 'aria-label': `Files of part ${n}` }),
    !fixed && h('div', { class: 'tools' }, h('button', { type: 'button', class: 'pill part-add', onclick: () => { into = w.more[i]; $('c-file').click(); } }, '+ Photo or video'), h('span', { class: 'left' })));
}
function drawParts(out) {
  const box = $('c-parts'), on = w.acc.filter(chains), id = on[0], key = `${w.more.length} ${out}`;
  $('c-chain').hidden = !id && !(w.more.length && w.acc.length);
  box.hidden = !id;
  // Boxes stay while someone types in them.
  if (box.dataset.key !== key) { box.dataset.key = key; box.replaceChildren(...w.more.map((_, i) => partBox(i, i + 1 < out))); }
  w.more.forEach((p, i) => {
    const el = box.children[i], text = el.querySelector('textarea'), left = Math.min(...(on.length ? on : ['th']).map(a => ACC[a].limit - size(a, p.text))), count = el.querySelector('.left');
    if (text.value !== p.text) text.value = p.text;
    el.querySelector('ul').replaceChildren(...thumbs(p, i + 1 < out));
    if (count) count.textContent = left > 300 ? '' : left < 0 ? `${-left} too many` : `${left} left`;
  });
  $('c-part').hidden = !id || w.more.length > 23;
  $('c-part').textContent = w.more.length ? '+ Add another part' : '+ Make it a thread';
  $('c-chain-note').hidden = !w.more.length;
  $('c-chain-note').textContent = !id ? `Only the first text goes out on ${new Intl.ListFormat('en').format(w.acc.map(a => ACC[a].name))}. Pick Threads as well to send the other ${w.more.length === 1 ? 'part' : `${w.more.length} parts`}.` : out ? `The parts that are out stay as they are. The rest goes out from part ${out + 1}.` : `The parts are one thread on ${new Intl.ListFormat('en').format(on.map(a => ACC[a].name))}.${w.acc.length > on.length ? ' The other places get only the first text.' : ''}${on.includes('x') ? ' X cannot schedule a thread. Tapal tells you when it is time, and helps you post it there.' : ''}`;
}
function removePart(i) {
  const mine = w, [gone] = w.more.splice(i, 1);
  changed();
  $('c-part').focus();
  if (gone.text.trim() || gone.media.length) toast(`Part ${i + 2} is removed.`, 'Undo', () => { if (w === mine && $('composer').open) { w.more.splice(i, 0, gone); changed(); $('part-' + i).focus(); } });
}
// Cuts the first text (-1) or that of a part, and puts the rest in new parts right after it.
function split(id, i) {
  if (i < 0 && id in w.per) { w.text = w.per[id]; delete w.per[id]; }
  const [first, ...rest] = pieces(id, i < 0 ? w.text : w.more[i].text);
  (i < 0 ? w : w.more[i]).text = first;
  w.more.splice(i + 1, 0, ...rest.map(text => ({ text, media: [] })));
  changed();
  toast(`Split into ${rest.length + 1} parts. Read them once, and add photos where you like.`);
}
function toggle(id) {
  const adding = !w.acc.includes(id);
  w.acc = Object.keys(ACC).filter(a => a === id ? adding : w.acc.includes(a));
  view = adding ? id : w.acc.includes(view) ? view : w.acc[0];
  if (untimed && w.acc.length) { w.date = nextUsual(w.acc) || nine(); drawWhen(); }
  changed();
}
function draw() {
  const keep = document.activeElement?.dataset?.acc;
  $('c-acc').replaceChildren(...Object.entries(ACC).filter(([id]) => offered().includes(id) || w.acc.includes(id) || orig?.acc.includes(id)).map(([id, a]) => { const bad = w.acc.includes(id) && issue(id), had = orig && sent(orig, id), fixed = partsOut(orig, id) > 0; return h('button', { type: 'button', class: 'acc', disabled: had || fixed, 'data-p': id, 'data-acc': id, 'aria-pressed': String(w.acc.includes(id)), 'aria-label': a.name + (had ? ', already posted' : fixed ? ', partly posted' : bad ? ', needs a fix' : ''), onclick: () => toggle(id) }, h('span', {}, had ? '✓' : sign(id)), had ? `${a.name}: posted` : a.name, bad && h('b', {}, '!')); }));
  if (keep) $('c-acc').querySelector(`[data-acc=${keep}]`)?.focus();
  const t = w.text;
  if ($('c-text').value !== t) $('c-text').value = t;
  const tight = w.acc.filter(a => !(a in w.per)).sort((a, b) => ACC[a].limit - size(a, t) - ACC[b].limit + size(b, t))[0];
  const left = tight && ACC[tight].limit - size(tight, t);
  $('c-count').textContent = !tight || left > 300 ? '' : left < 0 ? `${-left} too many for ${ACC[tight].name}` : `${left} left for ${ACC[tight].name}`;
  $('c-count').className = left < 0 ? 'over' : '';
  $('c-text').setAttribute('aria-invalid', String(left < 0));
  const out = partsOut(orig, begun(orig));
  $('c-text').disabled = $('c-add').disabled = out > 0;
  $('c-media').replaceChildren(...thumbs(w, out > 0));
  drawParts(out);
  drawPoll(out);
  drawLink(out);
  const can = w.acc.length > 0, replies = w.acc.every(id => id === 'th' || id === 'x');
  $('c-first').textContent = replies ? '+ First reply' : '+ First comment';
  $('c-comment-label').textContent = replies ? 'First reply' : 'First comment';
  $('c-first').hidden = !can || commenting;
  $('c-comment-box').hidden = !can || !commenting;
  if ($('c-comment').value !== w.comment) $('c-comment').value = w.comment;
  const byHand = ACC.x?.hand && w.acc.includes('x'), story = w.acc.filter(id => kindOf(id, w.options) === 'Story'), mute = w.acc.filter(id => quiet(id, w.options)), auto = w.acc.filter(id => (id !== 'x' || !byHand) && !story.includes(id) && !mute.includes(id));
  $('c-comment-on').replaceChildren([auto.length && `Added right after the post goes out on ${new Intl.ListFormat('en').format(auto.map(id => ACC[id].name + (chains(id) && w.more.length ? ' (under the last part)' : '')))}.`,
    story.length && `Not on ${new Intl.ListFormat('en').format(story.map(id => ACC[id].name))}, as a Story has no comments.`,
    mute.length && `Not on YouTube, as a video that is private or made for kids has no comments.`,
    byHand && (w.more.length ? 'On X it is the last part of the thread.' : withReply(w) || !w.comment.trim() ? 'On X it goes into the post itself, at the end.' : 'It does not fit into the post on X, so you add it there yourself. Tapal tells you when, and copies it for you.')].filter(Boolean).join(' '),
    byHand && !w.more.length && w.comment.trim() && w.acc.every(chains) ? link('Make it a separate post in a thread', () => {
      w.more.push({ text: w.comment.trim(), media: [] });
      w.comment = '';
      commenting = false;
      changed();
      $('part-0').focus();
    }) : '');
  drawOptions();
  drawUsual();
  drawPlan();
  look();
}
// Says in plain words what the big button will do.
function drawPlan() {
  const list = ids => new Intl.ListFormat('en').format(ids.map(id => ACC[id].name)), hand = w.acc.filter(id => ACC[id].hand && !ACC[id].expires), auto = w.acc.filter(id => !hand.includes(id));
  const day = dayName(w.date), short = /^[TY]o/.test(day) ? day : fmt(w.date, { weekday: 'short', day: 'numeric', month: 'short' });
  $('c-go').replaceChildren(...(orig?.status === 'scheduled' ? [h('b', {}, 'Save changes')] : [h('b', {}, auto.length ? 'Schedule' : 'Plan'), h('span', {}, ` for ${short.replace(/^To/, 'to')}, ${clock(w.date)}`)]));
  const stuck = w.acc.map(id => issue(id)?.[0]).find(Boolean);
  $('c-plan').replaceChildren(...(step === 1 || step === 2 ? [`Step ${step} of 3. Nothing goes out yet.`] : !w.acc.length ? ['Pick where it should go first.'] : w.date < now() ? ['That time has already passed. Pick a later one.']
    : stuck ? [`Not ready yet. ${stuck}`] : [!live && h('b', {}, 'Practice: '), auto.length && h('span', {}, 'Goes out by itself on ', h('b', {}, list(auto)), `, ${when(w.date).replace(/^To/, 'to')}. `), hand.length && h('span', {}, `On ${list(hand)}, you post it yourself${auto.length ? '' : `, ${when(w.date).replace(/^To/, 'to')}`}. Tapal helps you.`)].filter(Boolean)));
}
// How many of the rare options are in use.
const extras = () => [...$('c-extra').querySelectorAll('select, input')].filter(el => el.value && !el.closest('[hidden]')).length;
const META = [['c-join', 'onePicture'], ['c-feed', 'reelsOnly'], ['c-ai', 'ai'], ['c-paid', 'paid']];
function drawOptions() {
  const o = w.options, meta = w.acc.some(id => id === 'fb' || id === 'ig'), video = w.media.some(m => m.kind === 'video'), cover = files.get(o.cover);
  $('c-kind-box').hidden = !meta;
  $('c-kind').value = o.kind || '';
  $('c-story').hidden = !w.acc.some(id => kindOf(id, o) === 'Story') || !w.text.trim();
  const swipe = w.acc.some(id => swipes(id, o, w.media));
  $('c-photos-box').hidden = !(w.acc.some(linked) && slides(w.media));
  $('c-photos').value = o.carousel ? '1' : '';
  $('c-join-box').hidden = !(w.acc.includes('x') && ACC.x.hand && [w, ...w.more].some(v => joinable(v.media)));
  $('c-join-note').hidden = $('c-join-box').hidden || !o.onePicture;
  $('c-join-note').textContent = 'You paste only once on X. Look at the preview: small words can get hard to read on a phone.' + ([w, ...w.more].some(v => joinable(v.media) && altTogether(w, v.media).length > ALT_MAX) ? ` The alt texts are over ${ALT_MAX} characters together, so shorten them, or the end is cut on X.` : '');
  const yt = w.acc.includes('yt'), linkOn = !!o.link && !w.media.length && w.acc.some(linked);
  $('c-title-label').textContent = yt ? 'YouTube title' : swipe ? 'Carousel title' : linkOn ? 'Link title on LinkedIn' : 'PDF title';
  $('c-title-box').hidden = !(yt || swipe || linkOn || w.acc.some(linked) && w.media.some(m => m.kind === 'pdf'));
  $('c-topic-box').hidden = !w.acc.includes('th');
  for (const k of ['title', 'topic']) if ($('c-' + k).value !== (o[k] || '')) $('c-' + k).value = o[k] || '';
  $('c-cover-box').hidden = !(video && w.acc.some(covers) || linkOn);
  drawPeople();
  drawPlaylists();
  $('c-more').hidden = !w.acc.some(linked);
  $('c-sees-box').hidden = !w.acc.includes('li');
  $('c-sees').value = o.connections ? '1' : '';
  $('c-reposts').value = o.noReposts ? '1' : '';
  const ig = w.acc.includes('ig'), fb = w.acc.includes('fb'), fbAI = fb && takesAI('fb', o, w.media), th = w.acc.includes('th'), x = w.acc.includes('x'), list = names => new Intl.ListFormat('en').format(names.filter(Boolean));
  $('c-meta').hidden = !(ig || th || x || fbAI || yt);
  $('c-tube').hidden = $('c-terms').hidden = !yt;
  $('c-visible').value = o.visible || '';
  $('c-kids').value = o.kids ? '1' : '';
  $('c-feed-box').hidden = !(ig && video && w.media.length === 1 && o.kind !== 'story');
  $('c-paid-box').hidden = !(ig || x || yt);
  $('c-replies-box').hidden = !(th || x);
  $('c-replies-on').textContent = list([th && 'Threads', x && 'X']);
  // A choice that only one of them has goes away without it, unless it is still picked: then issue() asks for another.
  for (const el of $('c-replies').options) el.hidden = el.disabled = (el.value === 'followers' && !th || el.value === 'verified' && !x) && el.value !== o.replies;
  $('c-replies').value = o.replies || '';
  $('c-ai-note').hidden = !(o.ai && fb && !fbAI);
  $('c-ai-x').hidden = !(o.ai && x && !w.media.length);
  for (const [id, k] of META) $(id).value = o[k] ? '1' : '';
  $('c-extra').hidden = !w.acc.length;
  $('c-extra-on').textContent = extras() ? `${extras()} in use` : '';
  $('c-cover').replaceChildren(...(cover ? [pic(cover), link(linkOn ? 'Remove picture' : 'Remove cover', () => { delete o.cover; changed(); $('c-cover').querySelector('button').focus(); })] : [link(linkOn ? '+ Picture for the link on LinkedIn' : '+ Video cover', () => $('c-cover-file').click())]));
}
$('c-extra').ontoggle = () => { if ($('c-extra').contains(document.activeElement)) $('c-extra').scrollIntoView({ block: 'nearest' }); }; // not when it opens with the post
$('c-replies').onchange = e => { w.options.replies = e.target.value; changed(); };
$('c-visible').onchange = e => { w.options.visible = e.target.value; changed(); };
$('c-kind').onchange = e => { w.options.kind = e.target.value; changed(); };
$('c-photos').onchange = e => { w.options.carousel = !!e.target.value; if (w.options.carousel) w.options.title ||= w.text.trim().split('\n')[0].slice(0, 100); changed(); };
for (const [id, k] of [['c-sees', 'connections'], ['c-kids', 'kids'], ['c-reposts', 'noReposts'], ...META]) $(id).onchange = e => { w.options[k] = !!e.target.value; changed(); };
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
  sheet('Describe this picture', pic(m, '', true), h('label', { for: 'alt', id: 'alt-help' }, 'Say what is in it, for people who cannot see it. This is called alt text.'), box, left, pill('Done', () => $('sheet').close(), 'primary'));
  $('sheet').addEventListener('close', () => $('composer').querySelector(`[data-alt="${m.id}"]`)?.focus(), { once: true });
  box.focus();
}
function look() {
  const box = document.querySelector('.look'), bad = w.acc.length ? issue(view) : tried && ['Pick at least one place to post.', 'Pick a place', () => { if (step) goStep(1); $('c-acc').querySelector('button').focus(); }];
  $('c-issue').hidden = !bad;
  $('c-issue').replaceChildren(...(bad ? [bad[0], bad[1] && link(bad[1], () => { if (step) goStep(2); bad[2](); })].filter(Boolean) : []));
  const again = repeats();
  if ($('c-same').textContent !== again) { $('c-same').textContent = again; $('c-same').className = again && 'issue'; } // read aloud only when it changes
  $('c-cost').hidden = !w.acc.includes('x') || ACC.x.hand;
  const cost = xCost(textOf('x'), w.comment, w.media.length, w.media.filter(m => m.kind === 'image' && altOf(w, m).trim()).length), { spent, cap } = xCosts;
  const month = d => d.toLocaleDateString('sv-SE', { timeZone: zone }).slice(0, 7), over = cost > cap ? `Your limit is ${usd(cap)} for a whole month, so it would be stopped. You can raise it in Settings.`
    : spent + cost > cap && month(w.date) === month(now()) ? `Only ${usd(Math.max(0, cap - spent))} is left of your limit this month, so it would be stopped. Raise the limit in Settings, or pick a day next month.` : '';
  $('c-cost').className = over && 'issue';
  $('c-cost').textContent = `X charges about ${usd(cost)} for this${[textOf('x'), w.comment].some(hasLink) ? ', mostly for the link' : [textOf('x'), w.comment].some(t => MAYBE_LINK.test(t)) ? ', because X may take a word with a dot in it for a link' : ''}. ${over}`;
  // While typing only the words change, so a PDF, video or carousel is not reloaded on every key.
  const key = JSON.stringify([view, w.acc.map(id => [id, !!issue(id)]), w.per[view], w.media.map(m => [m.url, altOf(w, m)]), w.more.map(p => p.media.map(m => [m.url, altOf(w, m)])), { ...w.options, title: !!w.options.title?.trim(), link: !!w.options.link, poll: !!w.options.poll, people: !!w.options.people?.length, collaborators: !!w.options.collaborators?.length, playlist: null }, w.date.toDateString(), blank(w)]);
  if (w.acc.length && box.dataset.key === key) {
    const fresh = postView(view, face(view, w)[0], w.media, w.date, {}, face(view, w)[1], w.options, w.more), all = (el, part) => [...(el.matches('.pv') ? [el] : el.querySelectorAll('.pv'))].map(e => e.querySelector(part));
    for (const part of ['.say', '.reply', '.doc', '.site', '.poll', 'header']) { const now = all(fresh, part); all(box, part).forEach((el, i) => now[i] && el?.replaceWith(now[i])); }
    return;
  }
  box.dataset.key = w.acc.length ? key : '';
  if (!w.acc.length) return box.replaceChildren(h('p', { class: 'quote' }, 'Pick a place to post, and its preview shows here.'));
  const pick = id => { view = id; draw(); box.querySelector(`[data-tab=${id}]`)?.focus(); }, i = w.acc.indexOf(view), many = w.acc.length > 1;
  const keep = box.querySelector('.slide')?.scrollLeft;
  box.replaceChildren(...[tabs(w.acc, view, pick, issue), postView(view, face(view, w)[0], w.media, w.date, w.alt, face(view, w)[1], w.options, w.more),
    many && !blank(w) && !partsOut(orig, view) && link(`Make a separate version for ${ACC[view].name}`, () => separate(view))].filter(Boolean));
  if (keep) box.querySelector('.slide')?.scrollTo({ left: keep, behavior: 'instant' });
  let from, y;
  const pv = box.querySelector('.chain, .pv');
  pv.addEventListener('touchstart', e => { from = e.target.closest('.slide') ? null : e.touches[0].clientX; y = e.touches[0].clientY; }, { passive: true });
  pv.addEventListener('touchend', e => { const d = e.changedTouches[0].clientX - from; if (from != null && many && Math.abs(d) > 60 && Math.abs(d) > 2 * Math.abs(e.changedTouches[0].clientY - y)) pick(w.acc[(i + (d < 0 ? 1 : -1) + w.acc.length) % w.acc.length]); });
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
    if ($('composer').open) {
      const shut = new Promise(done => $('composer').addEventListener('close', done, { once: true })); // it puts the focus back, so what comes next can take it
      $('composer').close();
      await shut;
    }
    return p;
  } catch (e) { tell(e); if (drafting()) autosave(mine); } finally { busy = false; }
}
// Enter in a small field would schedule the post before it is finished.
$('composer').querySelector('form').onkeydown = e => { if (e.key === 'Enter' && e.target.matches('input')) e.preventDefault(); };
$('composer').querySelector('form').onsubmit = e => { e.preventDefault(); step && step < 3 ? next() : schedule(); };
async function schedule() {
  if (!ready(true)) return;
  const p = await commit();
  if (!p) return;
  const ends = endsNote(p);
  const other = p.idea && posts.find(q => q.idea === p.idea && q.id !== p.id && q.status === 'draft' && same(q.date, p.date)); // easy to forget after "Make a separate version"
  toast(`${p.acc.every(id => ACC[id].hand && !ACC[id].expires) ? 'Planned' : 'Scheduled'} for ${when(p.date).replace(/^To/, 'to')}.` + ends + (other ? ` The version for ${new Intl.ListFormat('en').format(other.acc.map(id => ACC[id].name))} is still a draft.` : ''),
    early(p) ? 'Schedule it on X' : other && 'Open the draft', () => early(p) ? planOnX(p) : compose(other, other), ends || early(p) || other ? 12 : 6);
}
$('c-now').onclick = () => {
  if (!ready(false)) return;
  const names = new Intl.ListFormat('en').format(w.acc.map(id => ACC[id].name)), hand = w.acc.includes('x') && ACC.x.hand;
  sheet('Post this now?', h('p', {}, `It goes to ${names} right away, and not at the time you picked.`, hand && ' X opens, and you post it there yourself.', !live && ` This is practice mode, so Tapal does not really post${hand && w.acc.length > 1 ? ' to the others' : ''}.`), hand && careful(),
    pill('Yes, post it now', closing(sendNow), 'primary'), pill('Not yet', () => $('sheet').close()));
};
async function sendNow() {
  const date = w.date, planned = orig?.status === 'scheduled';
  const p = await commit({ now: true });
  if (!p) return;
  const byHand = ACC.x.hand && p.acc.includes('x') && !sent(p, 'x');
  watched = p.id;
  if (byHand) postOnX(p);
  if (!byHand || p.acc.length > 1) urgent('Posting in a few seconds…', 'Undo', () => {
    $('sheet').close();
    const draft = !planned || date < now();
    save({ ...p, date }, { draft }).then(q => { if (draft) compose(q, q); else focusPost(q); toast(draft ? 'Stopped. It is a draft now.' : `Stopped. It is planned for ${when(date)} again.`); }, tell);
  }, 5);
}
$('composer').addEventListener('close', async () => {
  const kept = w, was = orig;
  was ? focusPost(was) : $('write').focus();
  if (finished || !dirty) return;
  if (!drafting()) return toast('Your changes were not saved.', 'Keep editing', () => { compose(kept, was); changed(); });
  if (!blank(kept) || kept.adding) {
    // Saving again for nothing would make the post look changed to someone who opens it right away.
    const ok = $('c-saved').textContent === 'Draft saved' || await autosave(kept);
    return toast(ok ? 'Saved as a draft. It does not go out until you schedule it.' : 'Your last changes could not be saved.', !ok && 'Open it again', () => { compose(kept, was); changed(); }, ok ? 6 : 30);
  }
  clearTimeout(saveTimer);
  await queue;
  if (kept.id && !was?.acc.some(id => sent(was, id))) api('DELETE', '/posts/' + kept.id).then(r => apply(r.state), tell);
});
addEventListener('beforeunload', e => { if (uploads || $('composer').open && dirty && !finished && !(drafting() && $('c-saved').textContent === 'Draft saved')) e.preventDefault(); });
// Drafts save themselves. Changes to a planned post do not, so nothing is thrown away without asking.
function leave() {
  if (uploads && !finished) return toast('Your file is still being added. Try again in a moment.');
  if (finished || !dirty || drafting()) return $('composer').close();
  const planned = waits(orig);
  sheet(planned ? 'Save your changes?' : 'Close without scheduling?', h('p', {}, planned ? 'This post is already planned. Without saving, it goes out as it was before.' : 'This post did not go out. It goes out only if you schedule it again.'), pill(planned ? 'Save changes' : `Schedule it for ${when(w.date).replace(/^To/, 'to')}`, closing(schedule), 'primary'),
    pill('Keep editing', () => $('sheet').close()), pill('Throw the changes away', closing(() => { dirty = false; clearTimeout(saveTimer); $('composer').close(); }), 'warn'));
}
$('composer').addEventListener('cancel', e => { if (e.target === $('composer')) { e.preventDefault(); leave(); } }); // a file picker sends one too
$('c-close').onclick = leave;
addEventListener('popstate', () => { if ($('sheet').open) $('sheet').close(); else if ($('composer').open) leave(); if ($('composer').open) history.pushState({ writing: true }, ''); });
new ResizeObserver(([e]) => e.target.offsetHeight && $('composer').style.setProperty('--foot', `${e.target.offsetHeight}px`)).observe($('composer').querySelector('footer')); // what must stay clear of it
$('c-text').oninput = e => { w.text = e.target.value; changed(); };
$('c-comment').oninput = e => { w.comment = e.target.value; changed(); };
$('c-first').onclick = () => { commenting = true; draw(); $('c-comment').focus(); };
$('c-part').onclick = () => { w.more.push({ text: '', media: [] }); changed(); $('part-' + (w.more.length - 1)).focus(); };
$('c-add').onclick = () => { into = null; $('c-file').click(); };
$('c-file').onchange = e => { add(e.target.files, into || w); e.target.value = ''; };
// The part that something was pasted or dropped on, or the post itself.
const partAt = el => { const i = el.closest?.('.part')?.dataset.part; return i == null ? begun(orig) ? null : w : i < partsOut(orig, begun(orig)) - 1 ? null : w.more[i]; };
const adding = on => { for (const [b, label] of [[$('c-add'), '+ Photo, video or PDF'], ...[...document.querySelectorAll('.part-add')].map(b => [b, '+ Photo or video'])]) b.textContent = on ? 'Adding…' : label; };
async function add(list, to = w) {
  if (!to) return toast('This part is already out. Drop the file on a part that is not.');
  const mine = w, draft = drafting(), refused = [];
  mine.adding = (mine.adding || 0) + 1;
  for (const f of [...list]) {
    uploads++;
    adding(true);
    try { const m = await api('POST', '/media?name=' + encodeURIComponent(f.name), f); to.media.push(m); files.set(m.id, m); if (m.kind === 'pdf') mine.options.title ||= f.name.replace(/\.pdf$/i, ''); if (w === mine && $('composer').open) changed(); } catch (e) { refused.push(e.message); }
    if (!--uploads) adding(false);
  }
  mine.adding--;
  if (refused.length) toast(refused.length > 1 ? `${refused.length} files were not added. ${refused[0]}` : refused[0], '', null, 10);
  // The window was closed before the upload ended.
  if (draft && !mine.done && !blank(mine) && !(w === mine && $('composer').open)) toast(await autosave(mine) ? `Your file was added to the draft for ${when(mine.date)}.` : 'Your file could not be added to the draft.');
}
$('composer').addEventListener('paste', e => { if (e.clipboardData.files.length) { e.preventDefault(); add(e.clipboardData.files, partAt(e.target)); } });
const hasFiles = e => e.dataTransfer?.types.includes('Files');
document.addEventListener('dragover', e => { if (hasFiles(e)) e.preventDefault(); });
document.addEventListener('drop', e => { if (hasFiles(e)) { e.preventDefault(); if (!$('composer').open) compose(); if ($('composer').open) add(e.dataTransfer.files, partAt(e.target)); } });
