// X by hand: at the planned time, or before it with the scheduler that x.com has itself, which takes no threads.
const early = p => ACC.x.hand && !p.more.length && p.status !== 'draft' && p.date > now() && p.targets.x?.status === 'scheduled';
const nextForX = () => posts.filter(early).sort((a, b) => a.date - b.date)[0];
// X schedules no reply. So by hand, the first reply goes into the post itself, or stays apart if the two do not fit.
function withReply(v) {
  if (v.more?.length) return '';
  const reply = v.comment.trim(), both = [textOf('x', v).trimEnd(), reply].filter(Boolean).join('\n\n');
  return ACC.x.hand && reply && size('x', both) <= ACC.x.limit ? both : '';
}
const face = (id, v) => id === 'x' && withReply(v) ? [withReply(v), ''] : [textOf(id, v), v.comment]; // text and comment as they go out
// What the user posts on X, in order: one post, or a thread. A reply that is apart goes last, unless the scheduler of X takes the post.
const partsOnX = p => [{ text: face('x', p)[0], media: p.media }, ...p.more, ...(face('x', p)[1].trim() && !early(p) ? [{ text: p.comment.trim(), media: [] }] : [])];
const markOnX = async p => apply((await api('POST', `/posts/${p.id}/resolve`, { account: 'x', posted: true, reply: !!withReply(p) })).state);
// What the menu offers for X. When its scheduler cannot take the post, it says why.
function xChoice(p) {
  if (early(p)) return pill('Schedule it on X', () => planOnX(p));
  if (!ACC.x.hand || !p.acc.includes('x')) return;
  if (p.status === 'draft') return h('div', { class: 'why' }, h('p', {}, 'This is a draft. To schedule it on X, open it and choose Schedule first.'), pill('Open the draft', closing(() => compose(p, p)), 'primary'));
  if (p.targets.x?.status !== 'scheduled' || !p.more.length) return;
  return h('div', { class: 'why' }, h('p', {}, 'This is a thread, and X can only schedule single posts. Tapal tells you when it is time. To let X post it by itself, open it and remove the further parts.'),
    p.acc.every(id => id === 'x' || sent(p, id)) && pill('Post the thread on X now', async () => {
      try { await postOnX(await save(p, { now: true })); } catch (e) { tell(e); }
    }, 'primary'));
}
/* Several pictures as one, so the user pastes once on X. Only the page does this; the other places get the pictures themselves. */
const joinable = list => list.length > 1 && list.length < 10 && list.every(m => !m.gone && m.kind === 'image' && !/\.gif$/.test(m.url));
const joins = (options, list) => ACC.x.hand && !!options?.onePicture && joinable(list);
const altTogether = (p, list) => list.map((m, i) => altOf(p, m).trim() && `Picture ${i + 1}: ${altOf(p, m).trim()}`).filter(Boolean).join('\n');
// Puts pictures into rows without cutting anything off, in their order. Gives the rows whose shape is best for a post on X.
function rowsOf(ratios) {
  let best;
  for (let cuts = 0; cuts < 1 << ratios.length - 1; cuts++) {
    const rows = [[]];
    ratios.forEach((r, i) => { rows.at(-1).push(i); if (cuts >> i & 1) rows.push([]); });
    const highs = rows.map(row => 1 / row.reduce((sum, i) => sum + ratios[i], 0)), high = highs.reduce((a, b) => a + b);
    const off = Math.abs(Math.log(1 / high / 1.3)) + .4 * highs.reduce((sum, x) => sum + Math.abs(Math.log(x * rows.length / high)), 0) / rows.length;
    if (!best || off < best.off) best = { off, rows };
  }
  return best.rows;
}
async function drawJoined(list) {
  const pics = await Promise.all(list.map(async m => createImageBitmap(await (await fetch(m.url)).blob()))), ratios = pics.map(b => b.width / b.height), rows = rowsOf(ratios);
  for (const width of [2400, 1800, 1200]) {
    const gap = Math.round(width / 120), highs = rows.map(row => Math.round((width - gap * (row.length - 1)) / row.reduce((sum, i) => sum + ratios[i], 0)));
    const c = h('canvas', { width, height: highs.reduce((a, b) => a + b) + gap * (rows.length - 1) }), g = c.getContext('2d');
    g.fillStyle = '#fff';
    g.fillRect(0, 0, c.width, c.height);
    g.imageSmoothingQuality = 'high';
    let y = 0;
    rows.forEach((row, r) => {
      let x = 0;
      for (const i of row) { g.drawImage(pics[i], x, y, highs[r] * ratios[i], highs[r]); x += highs[r] * ratios[i] + gap; }
      y += highs[r] + gap;
    });
    const blob = await new Promise(done => c.toBlob(done, 'image/png'));
    if (blob.size < 5e6 || width === 1200) return { id: 'joined-' + list.map(m => m.id).join('-'), kind: 'image', name: 'joined.png', url: URL.createObjectURL(blob), blob }; // X takes pictures up to 5 MB
  }
}
const joined = new Map();
function join(list) {
  const key = list.map(m => m.url).join();
  if (!joined.has(key)) {
    const job = drawJoined(list).then(one => job.one = one);
    job.catch(() => joined.delete(key));
    joined.set(key, job);
  }
  return joined.get(key);
}
// The post with its pictures as the user wants them on X.
async function forX(p) {
  const alt = { ...p.alt }, media = async list => {
    if (!joins(p.options, list)) return list;
    const one = await join(list);
    alt[one.id] = altTogether(p, list).slice(0, ALT_MAX);
    return [one];
  };
  try { return { ...p, media: await media(p.media), more: await Promise.all(p.more.map(async v => ({ ...v, media: await media(v.media) }))), alt }; } catch { toast('Tapal could not join the pictures, so they stay apart.'); return p; }
}
async function planOnX(post) {
  const p = await forX(post);
  if (await floatOnX(p)) return $('sheet').close();
  onX(p, () => async () => {
    try {
      await markOnX(p);
      const next = nextForX();
      if (next) { planOnX(next); return toast('Done. Here is the next one.'); }
      $('sheet').close();
      toast('Done. X posts it by itself.');
    } catch (e) { tell(e); }
  }, true);
}
// With more to paste than one picture, the small window helps at the planned time too.
async function handOver(post, otherwise) {
  const p = await forX(post);
  if ((partsOnX(p).length > 1 || stills(p).length > 1 || altsOn(p).length) && await floatOnX(p)) return $('sheet').close();
  otherwise(p);
}
// A small window that stays above x.com while the user posts or schedules there. Chrome and Edge on a computer have it; elsewhere the sheet above does the same.
// It only shows and copies. Never let it touch x.com: the rules of X forbid scripts on its website.
async function floatOnX(p) {
  if (!window.documentPictureInPicture) return false;
  try {
    const first = stills(p)[0] && copyPNG(stills(p)[0]); // before the window, as X takes the focus
    await briefly(first);
    const win = await documentPictureInPicture.requestWindow({ width: 360, height: 680 }), d = win.document;
    d.documentElement.lang = 'en';
    d.title = 'Tapal for X';
    const css = new win.CSSStyleSheet();
    css.replaceSync([...document.styleSheets[0].cssRules].map(r => r.cssText).join('\n')); // at once, without loading it again
    d.adoptedStyleSheets = [css];
    d.body.id = 'float';
    // A browser opens one window for each click, so X opens too only if the user allows pop-ups for Tapal. Our own open() hides window.open.
    const tab = document.open(intent(p), '_blank', '');
    if (tab) tab.opener = null;
    fillFloat(win, p, { first, blocked: !tab });
    return true;
  } catch { return false; }
}
// Pictures and alt texts keep the number of their place in the post.
const kept = p => p.media.filter(m => !m.gone);
const named = (p, m) => kept(p).length > 1 ? `Picture ${kept(p).indexOf(m) + 1}` : 'The picture';
// X's link takes no alt text either.
const altsOn = (p, part = p) => kept(part).map((m, i) => [m, i + 1]).filter(([m]) => m.kind === 'image' && altOf(p, m).trim());
// The small window loads no files of its own, so Tapal's tab draws the picture.
function tiny(m) {
  const c = h('canvas', { width: 152, height: 96 }), pic = new Image();
  pic.onload = () => {
    const by = Math.max(c.width / pic.width, c.height / pic.height), wide = pic.width * by, high = pic.height * by;
    c.getContext('2d').drawImage(pic, (c.width - wide) / 2, (c.height - high) / 2, wide, high);
  };
  pic.src = m.url;
  return c;
}
// Fills the small window. Orange is only what is on the clipboard now; words say what comes next. Of a thread it shows part i. Gives a function that opens X.
function fillFloat(win, p, { first, blocked, i = 0, back } = {}) {
  const parts = partsOnX(p), part = parts[i], last = i === parts.length - 1, ahead = early(p);
  const files = kept(part), still = stills(part), alts = altsOn(p, part), left = posts.filter(q => early(q) && q.id !== p.id).length, step = pill('', () => forward());
  let pressed = Date.now();
  const status = h('p', { class: 'say', role: 'status' }), say = (...kids) => status.replaceChildren(...kids);
  const all = [], had = new Set();
  const waiting = () => all.find(it => !had.has(it)); // what is not copied yet, in order
  const mark = now => {
    if (now) had.add(now);
    for (const it of all) {
      it.button.classList.toggle('primary', it === now);
      it.button.setAttribute('aria-label', it.label + (it === now ? '. Copied now' : had.has(it) ? '. Copied before' : ''));
      it.sign.textContent = it === now ? `${it.n} Copied` : had.has(it) ? `✓ ${it.n}` : it.n;
    }
    const next = waiting();
    step.textContent = next ? `Next: copy ${next.what[0].toLowerCase()}${next.what.slice(1)}` : 'Next part';
    step.hidden = !next && last;
  };
  const track = async (it, job, quiet, hello = '') => {
    if (!quiet) say(`${hello}Copying ${it.what[0].toLowerCase()}${it.what.slice(1)}…`);
    const ok = await job;
    if (ok) mark(it);
    if (ok !== null && !quiet) say(...ok ? [hello + it.done()] : it.sorry);
  };
  const after = () => waiting() ? 'Then press Next here.' : !last ? 'Then choose Next part here.' : ahead ? 'Then set the time.' : `Then choose ${parts.length > 1 ? 'Post all' : 'Post'} on X.`;
  const item = (it, shape, ...kids) => {
    it.sign = h('span', {});
    it.button = h('button', { type: 'button', class: shape, onclick: () => track(it, it.copy()) }, kids, it.sign);
    all.push(it);
    return it;
  };
  const words = i > 0 && part.text.trim() && item({ n: 'Text', what: `Part ${i + 1}`, label: `Copy the text of part ${i + 1}`, copy: () => copyWords(part.text, win),
    done: () => `Part ${i + 1} is copied. On X, choose + next to Post, and press ${PASTE}. ${after()}`,
    sorry: [`Part ${i + 1} was not copied. Select it here: ${part.text}`] }, 'chip');
  const shots = still.map(m => {
    const n = files.indexOf(m) + 1, what = named(part, m);
    return item({ n, what, label: `Copy picture ${n}`, copy: () => copyPNG(m, win),
      done: () => `${what} is copied. Click ${i ? `part ${i + 1}` : 'your post'} on X and press ${PASTE}. ${after()}`,
      sorry: [`${what} was not copied. Press it again, or `, h('a', { class: 'link', href: m.url, download: m.name }, 'save it'), '.'] }, 'shot', tiny(m));
  });
  const texts = alts.map(([m, n]) => item({ n, what: `Alt text ${n}`, label: `Copy alt text ${n}`, copy: () => copyWords(altOf(p, m), win),
    done: () => `Alt text ${n} is copied. On X, open the description of ${files.length > 1 ? `picture ${n}` : 'the picture'} and press ${PASTE}. ${after()}`,
    sorry: [`Alt text ${n} was not copied. Select it here: ${altOf(p, m)}`] }, 'chip'));
  mark();
  const opener = pill(blocked ? 'Open X' : 'Open X again', () => go(), blocked ? 'primary' : '');
  // X starts an empty post each time, so the pictures start again too.
  const go = hello => {
    had.clear();
    mark();
    say(hello || '');
    opener.textContent = 'Open X again';
    opener.classList.remove('primary');
    const job = shots[0]?.copy();
    if (job) track(shots[0], job, false, hello);
    return goToX(p, win, job);
  };
  const saveAll = () => {
    files.forEach((m, k) => h('a', { href: m.url, download: files.length > 1 ? `${k + 1} ${m.name}` : m.name }).click()); // the number keeps their order
    say(files.length > 1 ? 'Saved to your downloads, with their numbers. On X, choose the picture icon and select them all.' : 'Saved to your downloads. On X, choose the picture icon and select it.');
  };
  const x12 = p.date.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
  const twice = () => Date.now() - pressed < 800 || void (pressed = Date.now()); // the second half of a double click, meant for what was here before
  const show = k => fillFloat(win, p, { i: k, back: true });
  // One button for the whole way: press it, paste on X, and press it again.
  const forward = () => {
    if (twice()) return;
    const next = waiting();
    if (next) track(next, next.copy()); else show(i + 1);
  };
  const done = last && pill(!ahead ? 'I posted it' : left ? 'I scheduled it. Next post' : 'I scheduled it on X', async () => {
    if (twice()) return;
    done.disabled = true;
    try {
      await markOnX(p);
      const next = ahead && nextForX();
      if (next) { fillFloat(win, await forX(next))('Next post. '); return; }
      win.document.body.replaceChildren(h('h1', {}, 'All done'), h('p', {}, ahead ? 'X posts them by itself. To change or stop one, do that on X too.' : 'It is marked as posted.'), pill('Close', () => win.close(), 'primary'));
    } catch (e) { say(e.message); done.disabled = false; }
  });
  win.document.body.replaceChildren(
    !ahead ? h('p', { class: 'on' }, parts.length > 1 ? 'Your thread on X' : 'On X', h('strong', {}, parts.length > 1 ? `Part ${i + 1} of ${parts.length}` : 'Post it now')) : h('p', { class: 'on' }, 'Set this on X', h('b', {}, fmt(p.date, { weekday: 'long', day: 'numeric', month: 'long' })), h('strong', {}, x12), clock(p.date) !== x12 && h('span', {}, `or ${clock(p.date)}`)),
    parts.length > 1 ? h('div', { class: 'copies' }, 'Go to part', h('div', {}, parts.map((_, k) => h('button', { type: 'button', class: 'chip', 'aria-label': `Part ${k + 1}`, 'aria-current': k === i && 'step', onclick: () => show(k) }, k + 1)))) : '',
    h('p', { class: 'quote' }, part.text || 'No text'),
    i ? '' : opener,
    words ? h('div', { class: 'copies' }, 'Press to copy', h('div', {}, words.button)) : '',
    files.length ? h('div', { class: 'copies' }, still.length ? words ? 'Pictures' : 'Press to copy' : 'Add on X', link(files.length > 1 ? 'Save all' : 'Save it', saveAll)) : '',
    shots.length ? h('div', { class: 'pics' }, shots.map(it => it.button)) : '',
    texts.length ? h('div', { class: 'copies' }, 'Alt text', h('div', {}, texts.map(it => it.button))) : '',
    status,
    ahead ? h('p', {}, `${files.length ? 'Last, choose' : 'Choose'} the calendar icon on X, this day and time, and Schedule.`)
      : h('p', {}, parts.length > 1 ? `When all ${parts.length} parts are on X, choose Post all there. The thread goes out right then.` : 'Last, choose Post on X. It goes out right then.'),
    ahead && face('x', p)[1] ? h('p', {}, 'X cannot schedule your first reply. Tapal tells you when to add it.') : '',
    !i && (p.options.replies || p.options.ai || p.options.paid) ? h('p', {}, 'Who can reply and labels do not go along. Set them on X.') : '',
    ahead && left ? h('p', { class: 'left' }, `${left} more after this`) : '', h('div', { class: 'stay' }, step, done || ''));
  if (blocked) say('X did not open. Choose Open X. To skip this click next time, allow pop-ups for Tapal in your browser.');
  if (first) track(shots[0], first, blocked);
  if (words) track(words, words.copy());
  else if (i && shots[0]) track(shots[0], shots[0].copy(), false, 'On X, choose + next to Post. ');
  else if (i) say('On X, choose + next to Post, and add the file there.');
  else if (back && shots[0]) track(shots[0], shots[0].copy());
  else if (back) say('The text of this part is in your post on X already.');
  return go;
}
const PASTE = /Mac|iP/.test(navigator.platform) ? 'Cmd+V' : 'Ctrl+V';
async function asPNG(m) {
  const blob = m.blob || await (await fetch(m.url)).blob();
  if (blob.type === 'image/png') return blob;
  const pic = await createImageBitmap(blob), c = h('canvas', { width: pic.width, height: pic.height });
  c.getContext('2d').drawImage(pic, 0, 0);
  return new Promise(done => c.toBlob(done, 'image/png')); // the only kind that browsers copy
}
const stills = p => navigator.clipboard?.write ? p.media.filter(m => !m.gone && m.kind === 'image' && !/\.gif$/.test(m.url)) : [];
const intent = p => 'https://x.com/intent/tweet?text=' + encodeURIComponent(face('x', p)[0]);
const copyPNG = (m, win = window) => copy(win, 'image/png', () => asPNG(m));
// A browser opens windows only shortly after a click, so a slow picture is not waited for.
const briefly = job => Promise.race([job, new Promise(done => setTimeout(done, 2500))]);
// Copies the first picture and opens X.
async function goToX(p, win = window, job = stills(p)[0] && copyPicture(p, stills(p)[0])) {
  if (job) await briefly(job);
  const a = h('a', { href: intent(p), target: '_blank', rel: 'noopener' });
  if (win !== window) win.document.body.append(a); // so that the click there counts
  a.click(); // window.open is our own open() here
  a.remove();
}
// After "Post now". Whoever closes this finds the post as "Post it now".
function postOnX(post) {
  return handOver(post, p => {
    onX(p, () => async () => {
      try { await markOnX(p); $('sheet').close(); toast('Marked as posted.'); } catch (e) { tell(e); }
    }, false, false);
    goToX(p);
  });
}
async function copyPicture(p, m) {
  const ok = await copyPNG(m);
  if (ok !== null) toast(ok ? `${named(p, m)} is copied. Now press ${PASTE} on X.` : `${named(p, m)} was not copied. Save the file instead.`);
}
function onX(p, answer, ahead, skip = !ahead) {
  const all = kept(p), many = all.length > 1, still = stills(p), reply = face('x', p)[1], rest = p.more.length ? partsOnX(p).slice(1) : [];
  const further = (v, n) => [h('p', {}, `Part ${n}: `, h('q', {}, v.text)), v.text.trim() && pill(`Copy part ${n}`, () => copyText(v.text, `Part ${n}`)),
    stills(v).map(m => pill(`Part ${n}: copy ${named(v, m).toLowerCase()}`, () => copyPicture(v, m))), altsOn(p, v).map(([m, k]) => pill(`Part ${n}: copy alt text ${k}`, () => copyText(altOf(p, m), `Alt text ${k}`))),
    kept(v).length > 0 && h('p', {}, 'Save: ', kept(v).map((m, k) => [k ? ' · ' : '', h('a', { class: 'link', href: m.url, download: m.name }, m.name)]).flat())].flat();
  sheet(ahead ? 'Schedule this on X' : 'Post this on X', shown({ ...p, acc: ['x'] }),
    h('p', {}, `1. Open X. Your text is filled in already.${still.length ? ` This also copies ${still.length > 1 ? 'the first picture' : 'the picture'}.` : ''}`),
    h('a', { class: 'pill primary', href: intent(p), target: '_blank', rel: 'noopener', onclick: e => { if (still.length) { e.preventDefault(); goToX(p); } } }, 'Open X'),
    all.length > 0 && [h('p', {}, still.length ? `2. Paste the picture into the post on X, with ${PASTE}.${many ? ' Then copy the next one here.' : ''}` : `2. Save ${many ? 'the files' : 'the file'} here, and add ${many ? 'them' : 'it'} on X.`),
      still.map(m => pill(many ? `Copy ${named(p, m).toLowerCase()}` : 'Copy the picture again', () => copyPicture(p, m))),
      altsOn(p).map(([m, n]) => pill(`Copy alt text ${n}`, () => copyText(altOf(p, m), `Alt text ${n}`))),
      h('p', {}, still.length ? 'Or save: ' : '', all.map((m, i) => [i ? ' · ' : '', h('a', { class: 'link', href: m.url, download: m.name }, m.name)]).flat())].flat(),
    ahead ? h('p', {}, `${all.length ? 3 : 2}. On X, choose the calendar icon and set the time to `, h('b', {}, when(p.date)), '. X starts with a time of its own, which Tapal cannot change. Then schedule it.')
      : rest.length ? [h('p', {}, `${all.length ? 3 : 2}. For each further part, choose + next to Post on X, and paste it there.`), rest.map((v, k) => further(v, k + 2)).flat(), h('p', {}, `${all.length ? 4 : 3}. Choose Post all.`)].flat()
      : reply ? [h('p', {}, `${all.length ? 3 : 2}. For your first reply, choose + next to Post on X, and paste it there: `, h('q', {}, reply)), pill('Copy the reply', () => copyText(reply, 'Your reply')), h('p', {}, `${all.length ? 4 : 3}. Post both together.`)]
      : h('p', {}, `${all.length ? 3 : 2}. Press Post there.`),
    ahead && reply && h('p', {}, 'Your first reply has to wait until the post is out. Tapal keeps it ready, and tells you when: ', h('q', {}, reply)),
    (p.options.replies || p.options.ai || p.options.paid) && h('p', {}, 'Who can reply and labels do not go along. Set them on X.'),
    h('p', {}, 'Done? Then tell Tapal:'), pill(ahead ? 'I scheduled it on X' : 'I posted it', answer(true)), skip && pill('Skip this one', answer(false)), cancel());
}
