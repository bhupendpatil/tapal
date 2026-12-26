// X by hand: at the planned time, or before it with the scheduler that x.com has itself.
const early = p => ACC.x.hand && p.status !== 'draft' && p.date > now() && p.targets.x?.status === 'scheduled';
const nextForX = () => posts.filter(early).sort((a, b) => a.date - b.date)[0];
// X schedules no reply. So by hand, the first reply goes into the post itself, or stays apart if the two do not fit.
function withReply(v) {
  const reply = v.comment.trim(), both = [textOf('x', v).trimEnd(), reply].filter(Boolean).join('\n\n');
  return ACC.x.hand && reply && size('x', both) <= ACC.x.limit ? both : '';
}
const face = (id, v) => id === 'x' && withReply(v) ? [withReply(v), ''] : [textOf(id, v), v.comment]; // text and comment as they go out
const markOnX = async p => apply((await api('POST', `/posts/${p.id}/resolve`, { account: 'x', posted: true, reply: !!withReply(p) })).state);
async function planOnX(p) {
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
// A small window that stays above x.com while the user schedules there. Chrome and Edge on a computer have it; elsewhere the sheet above does the same.
// It only shows and copies. Never let it touch x.com: the rules of X forbid scripts on its website.
async function floatOnX(p) {
  if (!window.documentPictureInPicture) return false;
  let said = '';
  try {
    if (stills(p)[0]) await copyFirst(p, window, text => { said = text; }); // first, as X takes the focus
    const win = await documentPictureInPicture.requestWindow({ width: 360, height: 600 }), d = win.document;
    d.documentElement.lang = 'en';
    d.title = 'Schedule on X';
    const css = new win.CSSStyleSheet();
    css.replaceSync([...document.styleSheets[0].cssRules].map(r => r.cssText).join('\n')); // at once, without loading it again
    d.adoptedStyleSheets = [css];
    d.body.id = 'float';
    // A browser opens one window for each click, so X opens too only if the user allows pop-ups for Tapal. Our own open() hides window.open.
    const tab = document.open(intent(p), '_blank', '');
    if (tab) tab.opener = null;
    fillFloat(win, p, tab ? said : 'Choose Open X. To skip this click next time, allow pop-ups for Tapal in your browser.');
    return true;
  } catch { return false; }
}
// Small numbered buttons. The one to press next stands out.
function copies(what, list, next) {
  const all = list.map(([n, copy], i) => h('button', { type: 'button', class: 'round', 'aria-label': `Copy ${what} ${n}`, onclick: () => { mark(i + 1); return copy(); } }, n));
  const mark = i => all.forEach((b, j) => b.classList.toggle('primary', i === j));
  mark(next);
  return all;
}
// X's link takes no alt text either. Each comes with the number of its picture.
const altsOn = p => p.media.filter(m => !m.gone && m.kind === 'image').map((m, i) => [m, i + 1]).filter(([m]) => altOf(p, m).trim());
function saveAll(files, say) {
  for (const m of files) h('a', { href: m.url, download: m.name }).click();
  say('Saved to your downloads. On X, choose the picture icon and select them all.');
}
function fillFloat(win, p, first) {
  const files = p.media.filter(m => !m.gone), still = stills(p), left = posts.filter(q => early(q) && q.id !== p.id).length, shownAt = Date.now();
  const alts = altsOn(p);
  const status = h('p', { class: 'say', role: 'status' }, first), say = text => { status.textContent = text; };
  const x12 = p.date.toLocaleTimeString('en-US', { hour: 'numeric', minute: '2-digit' });
  const done = pill(left ? 'I scheduled it. Next post' : 'I scheduled it on X', async () => {
    if (Date.now() - shownAt < 800) return; // the second half of a double click, meant for the post before
    done.disabled = true;
    try {
      await markOnX(p);
      const next = nextForX();
      if (next) { goToX(next, win, fillFloat(win, next, 'Done. This is the next one.')); return; }
      win.document.body.replaceChildren(h('h1', {}, 'All done'), h('p', {}, 'X posts them by itself. To change or stop one, do that on X too.'), pill('Close', () => win.close(), 'primary'));
    } catch (e) { say(e.message); done.disabled = false; }
  });
  win.document.body.replaceChildren(
    h('p', { class: 'on' }, 'Set this on X', h('b', {}, fmt(p.date, { weekday: 'long', day: 'numeric', month: 'long' })), h('strong', {}, x12), clock(p.date) !== x12 && h('span', {}, `or ${clock(p.date)}`)),
    h('p', { class: 'quote' }, face('x', p)[0] || 'No text'),
    pill(still.length ? 'Open X and copy the picture' : 'Open X', () => goToX(p, win, say), 'primary'),
    still.length > 1 ? h('div', { class: 'copies' }, 'Pictures', copies('picture', still.map((m, i) => [i + 1, () => copyPicture(m, win, say)]), 1), link('Save all', () => saveAll(files, say))) : '',
    alts.length ? h('div', { class: 'copies' }, 'Alt text', copies('alt text', alts.map(([m, n]) => [n, () => copyText(altOf(p, m), win, say, `Copied. On X, choose the description of picture ${n}, and press ${PASTE}.`)]), 0)) : '',
    ...(files.length > still.length ? [h('p', {}, 'Save and add on X: ', files.filter(m => !still.includes(m)).map((m, i) => [i ? ' · ' : '', h('a', { class: 'link', href: m.url, download: m.name }, m.name)]).flat())] : []),
    h('p', {}, `${still.length ? `Click into your post on X and press ${PASTE}, and the picture appears. Then choose` : 'Choose'} the calendar icon on X, this day and time, and Schedule.`),
    face('x', p)[1] ? h('p', {}, 'X cannot schedule your first reply. Tapal tells you when to add it.') : '',
    p.options.replies || p.options.ai || p.options.paid ? h('p', {}, 'Who can reply and labels do not go along. Set them on X.') : '',
    status, done, left ? h('p', { class: 'left' }, `${left} more after this`) : '');
  return say;
}
const PASTE = /Mac|iP/.test(navigator.platform) ? 'Cmd+V' : 'Ctrl+V';
async function asPNG(url) {
  const blob = await (await fetch(url)).blob();
  if (blob.type === 'image/png') return blob;
  const pic = await createImageBitmap(blob), c = h('canvas', { width: pic.width, height: pic.height });
  c.getContext('2d').drawImage(pic, 0, 0);
  return new Promise(done => c.toBlob(done, 'image/png')); // the only kind that browsers copy
}
const stills = p => navigator.clipboard?.write ? p.media.filter(m => !m.gone && m.kind === 'image' && !/\.gif$/.test(m.url)) : [];
const intent = p => 'https://x.com/intent/tweet?text=' + encodeURIComponent(face('x', p)[0]);
// A browser opens windows only shortly after a click, so a slow picture is not waited for.
const copyFirst = (p, win, say) => Promise.race([copyPicture(stills(p)[0], win, say), new Promise(done => setTimeout(done, 2500))]);
// Copies the first picture and opens X.
async function goToX(p, win = window, say = toast) {
  if (stills(p)[0]) await copyFirst(p, win, say);
  const a = h('a', { href: intent(p), target: '_blank', rel: 'noopener' });
  if (win !== window) win.document.body.append(a); // so that the click there counts
  a.click(); // window.open is our own open() here
  a.remove();
}
// After "Post now". Whoever closes this finds the post as "Post it now".
function postOnX(p) {
  onX(p, () => async () => {
    try { await markOnX(p); $('sheet').close(); toast('Marked as posted.'); } catch (e) { tell(e); }
  }, false, false);
  goToX(p);
}
const copyPicture = async (m, win = window, say = toast) => { try { await win.navigator.clipboard.write([new win.ClipboardItem({ 'image/png': asPNG(m.url) })]); say(`Copied. Now press ${PASTE} on X.`); } catch { say('Your browser did not copy it. Save the file instead.'); } };
function onX(p, answer, ahead, skip = !ahead) {
  const all = p.media.filter(m => !m.gone), many = all.length > 1, still = stills(p), reply = face('x', p)[1];
  sheet(ahead ? 'Schedule this on X' : 'Post this on X', shown({ ...p, acc: ['x'] }),
    h('p', {}, `1. Open X. Your text is filled in already${still.length ? `, and ${still.length > 1 ? 'the first picture' : 'the picture'} is copied` : ''}.`),
    h('a', { class: 'pill primary', href: intent(p), target: '_blank', rel: 'noopener', onclick: e => { if (still.length) { e.preventDefault(); goToX(p); } } }, 'Open X'),
    all.length > 0 && [h('p', {}, still.length ? `2. Paste the picture into the post on X, with ${PASTE}.${many ? ' Then copy the next one here.' : ''}` : `2. Save ${many ? 'the files' : 'the file'} here, and add ${many ? 'them' : 'it'} on X.`),
      still.map((m, i) => pill(still.length > 1 ? `Copy picture ${i + 1}` : 'Copy the picture again', () => copyPicture(m))),
      altsOn(p).map(([m, n]) => pill(`Copy alt text ${n}`, () => copyText(altOf(p, m)))),
      h('p', {}, still.length ? 'Or save: ' : '', all.map((m, i) => [i ? ' · ' : '', h('a', { class: 'link', href: m.url, download: m.name }, m.name)]).flat())].flat(),
    ahead ? h('p', {}, `${all.length ? 3 : 2}. On X, choose the calendar icon and set the time to `, h('b', {}, when(p.date)), '. X starts with a time of its own, which Tapal cannot change. Then schedule it.')
      : reply ? [h('p', {}, `${all.length ? 3 : 2}. For your first reply, choose + next to Post on X, and paste it there: `, h('q', {}, reply)), pill('Copy the reply', () => copyText(reply)), h('p', {}, `${all.length ? 4 : 3}. Post both together.`)]
      : h('p', {}, `${all.length ? 3 : 2}. Press Post there.`),
    ahead && reply && h('p', {}, 'Your first reply has to wait until the post is out. Tapal keeps it ready, and tells you when: ', h('q', {}, reply)),
    (p.options.replies || p.options.ai || p.options.paid) && h('p', {}, 'Who can reply and labels do not go along. Set them on X.'),
    h('p', {}, 'Done? Then tell Tapal:'), pill(ahead ? 'I scheduled it on X' : 'I posted it', answer(true)), skip && pill('Skip this one', answer(false)), cancel());
}
