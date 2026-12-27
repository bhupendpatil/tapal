'use strict';
// Bringing in ideas from folders.

const FOLDERS = { facebook: 1, instagram: 1, threads: 1, linkedin: 1, 'linkedin-page': 1, x: 1, youtube: 1 };
$('import').onclick = () => sheet('Import posts from a folder', h('p', {}, 'For posts you already prepared as folders on this computer. Tapal shows what it found first, and adds only what you pick, as drafts.'),
  pill('Choose a folder', closing(() => $('import-dir').click()), 'primary'), h('a', { class: 'link', href: '/guide#importing-from-folders' }, 'How the folders should look'), cancel());
$('import-dir').onchange = async e => {
  const picked = new Map();
  for (const f of e.target.files) {
    const parts = f.webkitRelativePath.split('/'), i = parts.findIndex(p => /^\d{4}-\d{2}-\d{2}/.test(p)), rest = parts.slice(i + 1);
    if (i >= 0 && (rest.length === 1 && rest[0] === 'post.md' || rest.length === 2 && FOLDERS[rest[0]])) picked.set(parts.slice(i).join('/'), f);
  }
  e.target.value = '';
  if (!picked.size) return toast('No ideas found. Pick a folder whose name starts with a date, such as 2027-01-15-spring-menu, or a folder that holds such folders.', '', null, 10);
  try {
    const words = await Promise.all([...picked].map(async ([name, f]) => [name, name.endsWith('.md') ? await f.text() : '']));
    chooseIdeas(await api('POST', '/import', { zone, files: Object.fromEntries(words) }), picked);
  } catch (err) { tell(err); }
};
function chooseIdeas({ ideas: found, problems }, picked) {
  const have = new Set([...ideas.values()].map(i => i.source));
  for (const i of found) for (const p of i.posts) { p.date = p.hasTime ? new Date(p.at) : zoned(p.at.slice(0, 10), ACC[p.platform].usual || '09:00', zone); }
  const rows = found.filter(i => i.posts.length).map(i => {
    const late = i.posts.filter(p => p.date < now()).length, days = [...new Set(i.posts.map(p => dayName(p.date)))], untimed = i.posts.filter(p => !p.hasTime);
    const box = h('input', { type: 'checkbox', checked: !have.has(i.folder) && late < i.posts.length, onchange: () => count() });
    const say = [have.has(i.folder) && 'Already imported.', late === i.posts.length ? 'All in the past.' : late && `${late} in the past.`, untimed.length > 0 && `${untimed.length} without a time, set to ${new Intl.ListFormat('en').format([...new Set(untimed.map(p => clock(p.date)))])}.`, i.left.length && `Left out: ${i.left.join(', ')}.`].filter(Boolean);
    return { idea: i, box, el: h('label', { class: 'pick' }, box, h('span', {}, h('b', {}, i.name), h('small', {}, `${days.slice(0, 2).join(' and ')} · ${i.posts.length} ${i.posts.length === 1 ? 'post' : 'posts'}`), say.length > 0 && h('small', {}, say.join(' '))), h('span', { class: 'badges' }, [...new Set(i.posts.map(p => p.platform))].map(badge))) };
  });
  rows.sort((a, b) => b.box.checked - a.box.checked); // new and upcoming ones first
  const go = pill('', () => bringIn(rows.filter(r => r.box.checked).map(r => r.idea), picked), 'primary');
  const count = () => { const n = rows.filter(r => r.box.checked).length; go.textContent = n ? `Add ${n} as drafts` : 'Pick at least one'; go.disabled = !n; };
  count();
  sheet(`Found ${rows.length} ${rows.length === 1 ? 'idea' : 'ideas'}`, h('p', {}, 'They are added as drafts. Nothing goes out until you schedule it.'), problems.map(p => h('p', { class: 'issue' }, p)), h('div', { class: 'picks' }, rows.map(r => r.el)), go, cancel());
}
// One idea at a time, each saved whole or not at all, so a problem never leaves half an idea behind.
async function bringIn(list, picked) {
  const note = h('p', { role: 'status' }), failed = [];
  let stop = false, added = 0, first;
  sheet('Adding your ideas', note, pill('Stop', () => { stop = true; }));
  const halt = () => { stop = true; };
  $('sheet').addEventListener('close', halt);
  for (const [n, i] of list.entries()) {
    if (stop) break;
    const done = new Map();
    const put = async name => {
      if (!done.has(name)) { note.textContent = `${n + 1} of ${list.length}: ${i.name}, ${name.split('/').slice(1).join(', ')}`; done.set(name, (await api('POST', '/media?name=' + encodeURIComponent(name.split('/').pop()), picked.get(name))).id); }
      return done.get(name);
    };
    try {
      const out = [];
      for (const p of i.posts) {
        const media = [];
        for (const f of p.files || []) media.push(await put(f));
        const alt = Object.fromEntries(Object.entries(p.alt || {}).map(([f, t]) => [done.get(f), t]));
        out.push({ date: p.date, text: p.text, acc: [p.platform], per: {}, media, alt, comment: p.comment, options: { kind: p.kind === 'post' ? '' : p.kind, cover: p.cover ? await put(p.cover) : 0, title: p.title, topic: p.topic } });
      }
      apply((await api('POST', '/ideas', { name: i.name, notes: i.notes, source: i.folder, posts: out })).state);
      added++;
      first ||= i.posts.map(p => p.date).sort((a, b) => a - b)[0];
    } catch (err) { failed.push([i.name, err.message]); }
  }
  $('sheet').removeEventListener('close', halt);
  const said = `Added ${added} ${added === 1 ? 'idea' : 'ideas'} as drafts.`;
  if (failed.length) return sheet(said, failed.map(([name, why]) => h('div', { class: 'todo' }, h('strong', {}, `${name} was not added`), h('p', {}, why))), cancel());
  $('sheet').close();
  toast(stop ? `Stopped. ${said}` : said, first && 'Show', () => { reveal(first); $('d' + key(first))?.scrollIntoView(); });
}
