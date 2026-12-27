// X by hand: at the planned time, or before it with the scheduler that x.com has itself, which takes no threads.
const early = p => ACC.x.hand && !p.more.length && p.status !== 'draft' && p.date - now() > 6e4 && p.targets.x?.status === 'scheduled';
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
const markOnX = async p => {
  apply((await api('POST', `/posts/${p.id}/resolve`, { account: 'x', posted: true, reply: !!withReply(p) })).state);
};
const careful = () => !live && h('p', { class: 'issue' }, 'Careful: X opens for real, also in practice mode. If you post there, everyone can see it. To only practise, close X again.');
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
// A small window that stays above x.com while the user posts or schedules there. Chrome, Edge and newer versions of Firefox have it on a computer; elsewhere the sheet above does the same.
// It only shows and copies. Never let it touch x.com: the rules of X forbid scripts on its website.
async function floatOnX(p) {
  if (!window.documentPictureInPicture) return false;
  try {
    const first = stills(p)[0] && copyPNG(stills(p)[0]); // before the window, as X takes the focus
    await briefly(first);
    const win = await documentPictureInPicture.requestWindow({ width: 360, height: 680 }), d = win.document;
    d.documentElement.lang = 'en';
    d.title = 'Tapal for X';
    d.documentElement.style.colorScheme = document.documentElement.style.colorScheme; // the Dark mode switch counts here too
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
// Fills the small window: everything to paste, sorted as it goes into X, and one orange button that copies the next thing. Gives a function that opens X.
function fillFloat(win, p, { first, blocked } = {}) {
  const parts = partsOnX(p), thread = parts.length > 1, ahead = early(p), left = posts.filter(q => early(q) && q.id !== p.id).length;
  const status = h('p', { class: 'say', role: 'status' }), say = (...kids) => status.replaceChildren(...kids);
  const all = [], had = new Set();
  let opened = !blocked, pressed = Date.now(), start; // start is the picture that is copied as X opens
  const waiting = () => all.find(it => !had.has(it)); // what is not copied yet, in order
  const finish = () => ahead ? 'choose the calendar icon on X, set this day and time, and choose Schedule.' : `choose ${thread ? 'Post all' : 'Post'} on X. It goes out right then.`;
  const mark = now => {
    if (now) had.add(now);
    for (const it of all) {
      const state = it === now ? it.did : had.has(it) ? '✓' : '';
      it.sign.textContent = state;
      it.button.className = it === now ? 'step now' : had.has(it) ? 'step had' : 'step';
      it.button.setAttribute('aria-label', `${it.label}${it === now ? `. ${it.did} now` : state && '. Done before'}`);
    }
    now?.button.scrollIntoView({ block: 'nearest' });
    const next = waiting();
    main.textContent = !opened ? 'Open X' : next ? `Next: ${next.what}` : finished;
    already.hidden = !opened || !next;
    again.hidden = !opened;
  };
  const track = async (it, job, quiet, hello = '') => {
    if (!quiet) say(`${hello}Copying ${it.what}…`);
    const ok = await job;
    if (ok) mark(it);
    if (ok !== null && !quiet) say(...ok ? [`${hello}${it.where}${waiting() ? '' : ` Then ${finish()}`}`] : it.sorry);
  };
  const item = (it, look, title, words) => {
    it.sign = h('span', { class: 'sign' });
    it.button = h('button', { type: 'button', onclick: () => track(it, it.copy()) }, look, h('span', { class: 'words' }, h('b', {}, title), words && h('small', {}, words)), it.sign);
    all.push(it);
    return h('li', {}, it.button);
  };
  const lists = parts.map((part, i) => {
    const files = kept(part), still = stills(part), of = thread ? ` of part ${i + 1}` : '', rows = [];
    const plus = `On X, choose + next to Post, then ${PASTE}.`;
    if (part.text.trim()) {
      rows.push(item({ what: `text${of}`, label: `Copy the text${of}`, did: 'Copied', copy: () => copyWords(part.text, win), where: i ? plus : `Click your post on X and ${PASTE}.`,
        sorry: [`The text was not copied. Select it here: ${part.text}`] }, h('span', { class: 'icon' }, 'T'), 'Text', part.text));
      if (!i) had.add(all.at(-1)); // the link of X fills it in
    }
    files.forEach((m, k) => {
      const n = files.length > 1 ? ` ${k + 1}` : '', kind = m.kind === 'image' ? 'picture' : 'video', saves = !still.includes(m);
      const place = i && !k && !part.text.trim() ? 'On X, choose + next to Post, then ' : `Click ${thread ? `part ${i + 1}` : 'your post'} on X, then `;
      rows.push(item(saves ? { what: `save ${kind}${n}${of}`, label: `Save ${kind}${n}${of}`, did: 'Saved', copy: async () => { h('a', { href: m.url, download: m.name }).click(); return true; }, where: `It is in your downloads. ${place}add it with the picture icon.` }
        : { what: `${kind}${n}${of}`, label: `Copy ${kind}${n}${of}`, did: 'Copied', copy: () => copyPNG(m, win), where: `${place}${PASTE}.`,
          sorry: [`The picture was not copied. Press it again, or `, h('a', { class: 'link', href: m.url, download: m.name }, 'save it'), '.'] },
      m.kind === 'image' ? tiny(m) : h('span', { class: 'icon' }, '▶'), `${kind[0].toUpperCase()}${kind.slice(1)}${n}`, saves && m.name));
      if (!i && m === still[0]) start = all.at(-1);
      if (m.kind === 'image' && altOf(p, m).trim()) rows.push(item({ what: `alt text${n}${of}`, label: `Copy alt text${n}${of}`, did: 'Copied', copy: () => copyWords(altOf(p, m), win), where: `On X, open the description of ${n ? `picture${n}` : 'the picture'}, then ${PASTE}.`,
        sorry: [`The alt text was not copied. Select it here: ${altOf(p, m)}`] }, h('span', { class: 'icon' }, 'ALT'), `Alt text${n}`, altOf(p, m)));
    });
    const saveAll = () => {
      still.forEach((m, k) => h('a', { href: m.url, download: `${k + 1} ${m.name}` }).click()); // the number keeps their order
      say('The pictures are in your downloads. On X, choose the picture icon and select them all.');
    };
    return h('section', {}, (thread || still.length > 1) && h('h2', {}, thread ? `Part ${i + 1}` : 'Your post', still.length > 1 && link('Save all pictures', saveAll)), h('ol', {}, rows));
  });
  // X starts an empty post each time, so everything starts again too.
  const go = hello => {
    opened = true;
    had.clear();
    if (parts[0].text.trim()) had.add(all[0]);
    const job = start?.copy();
    if (!job) begin(hello);
    mark();
    if (job) track(start, job, false, hello);
    return goToX(p, win, job || null);
  };
  const begin = (hello = '') => say(`${hello}Your text is on X already. ${waiting() ? 'Press Next.' : `Now ${finish()}`}`);
  const twice = () => Date.now() - pressed < 800 || void (pressed = Date.now()); // the second half of a double click, meant for what was here before
  const finished = !ahead ? 'I posted it' : left ? 'I scheduled it. Next post' : 'I scheduled it on X';
  const end = async () => {
    main.disabled = already.disabled = true;
    try {
      await markOnX(p);
      const next = ahead && nextForX();
      if (next) { fillFloat(win, await forX(next))('Next post. '); return; }
      win.document.body.replaceChildren(h('h1', {}, 'All done'), h('p', {}, ahead ? 'X posts them by itself. To change or stop one, do that on X too.' : 'It is marked as posted.'), pill('Close', () => win.close(), 'primary'));
    } catch (e) { say(e.message); main.disabled = already.disabled = false; }
  };
  const main = pill('', () => {
    if (twice()) return;
    const next = waiting();
    if (!opened) go(); else if (next) track(next, next.copy()); else end();
  }, 'primary');
  const already = link(finished, () => { if (!twice()) end(); }), again = link('Open X again', () => go());
  const x12 = p.date.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
  win.document.body.replaceChildren(
    h('p', { class: 'on' }, ahead ? h('span', {}, 'Set on X: ', h('b', {}, fmt(p.date, { weekday: 'short', day: 'numeric', month: 'long' }))) : h('span', {}, thread ? 'Your thread on X' : 'Your post on X'),
      h('strong', {}, ahead ? x12 : thread ? `${parts.length} parts` : 'Now')),
    status,
    h('div', { class: 'list' }, careful(), lists,
      ahead && face('x', p)[1] && h('p', {}, 'X cannot schedule your first reply. Tapal tells you when to add it.'),
      (p.options.replies || p.options.ai || p.options.paid) && h('p', {}, 'Who can reply and labels do not go along. Set them on X.')),
    h('div', { class: 'stay' }, main, h('div', {}, again, already), ahead && left > 0 && h('p', { class: 'left' }, `${left} more after this`)));
  mark();
  if (blocked) say('X did not open. Choose Open X. To skip this click next time, allow pop-ups for Tapal in your browser.');
  else if (!first) begin();
  if (first && start) track(start, first, blocked);
  return go;
}
const PASTE = matchMedia('(pointer: coarse)').matches ? 'press and hold, then tap Paste' : /Mac|iP/.test(navigator.platform) ? 'press Cmd+V' : 'press Ctrl+V';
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
  if (ok !== null) toast(ok ? `${named(p, m)} is copied. Now ${PASTE} on X.` : `${named(p, m)} was not copied. Save the file instead.`);
}
function onX(p, answer, ahead, skip = !ahead) {
  const all = kept(p), many = all.length > 1, still = stills(p), reply = face('x', p)[1], rest = p.more.length ? partsOnX(p).slice(1) : [];
  const further = (v, n) => [h('p', {}, `Part ${n}: `, h('q', {}, v.text)), v.text.trim() && pill(`Copy part ${n}`, () => copyText(v.text, `Part ${n}`)),
    stills(v).map(m => pill(`Part ${n}: copy ${named(v, m).toLowerCase()}`, () => copyPicture(v, m))), altsOn(p, v).map(([m, k]) => pill(`Part ${n}: copy alt text ${k}`, () => copyText(altOf(p, m), `Alt text ${k}`))),
    kept(v).length > 0 && h('p', {}, 'Save: ', kept(v).map((m, k) => [k ? ' · ' : '', h('a', { class: 'link', href: m.url, download: m.name }, m.name)]).flat())].flat();
  sheet(ahead ? 'Schedule this on X' : 'Post this on X', careful(), shown({ ...p, acc: ['x'] }),
    h('p', {}, `1. Open X. Your text is filled in already.${still.length ? ` This also copies ${still.length > 1 ? 'the first picture' : 'the picture'}.` : ''}`),
    h('a', { class: 'pill primary', href: intent(p), target: '_blank', rel: 'noopener', onclick: e => { if (still.length) { e.preventDefault(); goToX(p); } } }, 'Open X'),
    all.length > 0 && [h('p', {}, still.length ? `2. Paste the picture into the post on X: ${PASTE}.${many ? ' Then copy the next one here.' : ''}` : `2. Save ${many ? 'the files' : 'the file'} here, and add ${many ? 'them' : 'it'} on X.`),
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
