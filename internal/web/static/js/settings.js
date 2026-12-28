'use strict';
// Settings.

// Browsers still use some old city names.
const CITY = { Calcutta: 'Kolkata', Katmandu: 'Kathmandu', Saigon: 'Ho Chi Minh City', Rangoon: 'Yangon', Kiev: 'Kyiv' };
const place = z => z.replace(/[^/]+$/, c => CITY[c] || c).replace(/_/g, ' ').replaceAll('/', ', ');
// How logging in on a platform's own page went, as it sent the user back.
const DOOR = {
  li: { at: '/connect/linkedin', on: 'LinkedIn', title: 'LinkedIn profile', button: 'Connect LinkedIn', it: 'LinkedIn', what: 'account' },
  lp: { at: '/connect/linkedin-page', on: 'LinkedIn', title: 'LinkedIn Page', button: 'Connect LinkedIn Page', it: 'Your LinkedIn Page', what: 'Page' },
  th: { at: '/connect/threads', on: 'Threads', title: 'Threads', button: 'Connect Threads', it: 'Threads', what: 'account', renews: true },
  x: { at: '/connect/x', on: 'X', title: 'X', button: 'Connect X', it: 'X', what: 'account', renews: true },
  yt: { at: '/connect/youtube', on: 'YouTube', title: 'YouTube', button: 'Connect YouTube', it: 'YouTube', what: 'channel' },
};
// What to add when a login ends before one of these posts goes out. Tapal renews some by itself.
function endsNote(...list) {
  const ids = Object.keys(ACC).filter(id => ACC[id].expires && !DOOR[id]?.renews && list.some(p => p.status !== 'draft' && p.targets[id]?.status === 'scheduled' && ACC[id].expires < p.date));
  if (!ids.length) return '';
  return ` Your ${new Intl.ListFormat('en').format(ids.map(id => ACC[id].name))} ${ids.length > 1 ? 'logins end' : 'login ends'} before ${list.length > 1 ? 'all of them are out' : 'that'}. Connect again in Accounts before then.`;
}
const LOGIN = {
  connected: id => `${ACC[id].name} is connected as ${ACC[id].who}.`,
  choose: null, // asks instead
  cancelled: id => `${DOOR[id].on} was not connected, because you cancelled.`,
  expired: id => `That login took too long or was already used. Connect ${DOOR[id].on} again.`,
  other: id => `That is a different ${DOOR[id].on} ${DOOR[id].what}. Disconnect ${ACC[id].who} first.`,
  none: id => id === 'lp' ? 'This LinkedIn account may not post to any Page. Log in as an admin of your Page.' : `${DOOR[id].on} did not give every permission. Connect again, and allow everything it asks for.`,
  failed: id => `${DOOR[id].on} could not be connected. ${id === 'yt' ? 'Check that YouTube Data API v3 is turned on for your app at Google, and that this Google account has a channel. Then try' : 'Try'} again. Tapal's log has the details.`,
};
// Keys that are missing are explained in a window that stays, as a message would be gone before it is read.
function cannot(id, e) {
  if (!e.message.includes('.env')) return tell(e);
  const on = DOOR[id]?.on || ACC[id].name;
  if (!/^(Add|Run) /.test(e.message)) return sheet(`${on} is not connected`, h('p', {}, e.message), h('a', { class: 'link', href: `/guide#preparing-${HELP[id]}` }, 'Help with this step'), pill('Back', () => account(id), 'primary'));
  sheet(`${on} needs a one-time setup first`, h('p', {}, `Tapal posts with your own key from ${on}, so nobody else stands in between. You make the key once, and it takes some time. Whoever installed Tapal can do it for you.`),
    h('a', { class: 'pill primary', href: `/guide#preparing-${HELP[id]}` }, 'Show me the steps'), h('details', {}, h('summary', {}, 'What exactly is missing'), h('p', { class: 'quote' }, e.message)), pill('Back', () => account(id)));
}
const out = (href, label) => h('a', { href, target: '_blank', rel: 'noopener' }, label);
function login(id) {
  const { who, expires } = ACC[id], d = DOOR[id], ended = expires && expires < Date.now(), day = fmt(new Date(expires), { day: 'numeric', month: 'long' });
  const connect = async () => { try { const r = await api('POST', d.at); if (r.paste) paste(id, r.url); else location = r.url; } catch (e) { cannot(id, e); } };
  const forget = () => disconnect(id, d.at, d.it);
  return [    h('p', {}, !expires ? ACC[id].hand ? 'You post here by hand.' : 'Not connected.' : ended ? `The login of ${who} ended on ${day}. Connect again.` : `Connected as ${who}. ${d.renews ? `Lasts until ${day}, and Tapal renews it by itself.` : expires > Date.UTC(9000, 0) ? '' : `Log in again by ${day}.`}`, !live && ' Tapal is in practice mode, so nothing is really posted.'),
    !expires && h('p', { class: 'quote' }, `You log in on the page of ${d.on} itself. Tapal never sees your password.`),
    id === 'yt' && h('p', {}, 'By connecting, you agree to the ', out('https://www.youtube.com/t/terms', 'YouTube Terms of Service'), '. Google explains what it does with your data in its ', out('https://policies.google.com/privacy', 'Privacy Policy'), '. Your videos, titles and first comments go from this Tapal to YouTube, and nowhere else. You can take the permission back at any time here, or in your ', out('https://security.google.com/settings/security/permissions', 'Google account'), '.'),
    pill(expires ? 'Connect again' : d.button, connect, expires ? '' : 'primary'), expires > 0 && pill('Disconnect', forget), id === 'x' && !expires && byHand()];
}
// X charges for posts from apps, but not for its links that open with the text filled in.
function byHand() {
  const set = async on => {
    try { apply((await api('POST', '/settings/x-by-hand', { on })).state); settings(); toast(on ? 'You can now plan posts for X.' : 'X is off. Nothing waits to go out there any more.'); } catch (e) { box.checked = !on; tell(e); }
  };
  const box = h('input', { id: 's-hand', type: 'checkbox', checked: ACC.x.hand, onchange: () => box.checked || !waitingFor('x') ? set(box.checked)
    : sheet('Stop posting on X?', h('p', {}, `${lost('x')}Ticking this again does not bring them back.`), pill('Stop posting on X', () => set(false)), pill('Keep it on', () => account('x'), 'primary')) });
  return h('div', { class: 'picks' }, h('label', { class: 'pick' }, box, h('span', {}, h('b', {}, 'Post on X by hand, for free'), h('small', {}, `Tapal opens X with your text filled in. Schedule it there right away, or press Post at the planned time.${alerts ? ' An alert tells you when.' : ''}`))));
}
// For a Tapal without an https address of its own, which is all that Threads sends people back to.
function paste(id, url) {
  const box = h('input', { id: 's-paste', type: 'url', autocomplete: 'off', placeholder: 'https://tapal.example/…' });
  sheet(`Connect ${DOOR[id].on}`,
    h('ol', {}, h('li', {}, h('a', { href: url, target: '_blank', rel: 'noopener' }, `Open ${DOOR[id].on}`), ' and allow what it asks for.'),
      h('li', {}, 'You land on a page that does not open. That is meant to happen.'), h('li', {}, 'Copy the whole address of that page, and paste it here.')),
    h('label', { class: 'field' }, 'Address', box),
    pill('Connect', async () => {
      try { const r = await api('POST', DOOR[id].at + '/paste', { address: box.value }); apply(r.state); settings(); toast(LOGIN[r.result](id), null, null, 12); } catch (e) { tell(e); }
    }, 'primary'), cancel());
}
async function choosePage(page = '') {
  try {
    const r = await api('POST', DOOR.lp.at + '/choose', { page });
    if (r.pages) return whichPage('LinkedIn', r.pages, choosePage);
    apply(r.state); settings(); toast(LOGIN.connected('lp'));
  } catch (e) { tell(e); }
}
const whichPage = (where, pages, pick, what = 'Page') => sheet(`Which ${what}?`, h('p', {}, `Tapal posts to one ${where} ${what}.`), pages.map(p => pill(p.name, () => pick(p.id))), cancel());
// Facebook and Instagram use the same token from .env.
function meta(id) {
  const { who, expires } = ACC[id], ended = expires && expires < Date.now(), forever = expires > Date.UTC(9000, 0), name = id === 'fb' ? 'Facebook' : 'Instagram', path = '/connect/' + name.toLowerCase();
  const connect = async page => {
    try {
      const r = await api('POST', path, { page });
      if (r.pages) return whichPage(name, r.pages, connect, id === 'fb' ? 'Page' : 'account');
      apply(r.state); settings(); toast(`${name} is connected as ${ACC[id].who}.`);
    } catch (e) { cannot(id, e); }
  };
  const forget = () => disconnect(id, path, name);
  return [
    h('p', {}, !expires ? 'Not connected.' : ended ? `The login of ${who} has ended. Put a new token in .env, restart Tapal and connect again.` : `Connected as ${who}.${forever ? '' : ` The token ends on ${fmt(new Date(expires), { day: 'numeric', month: 'long' })}.`}`, !live && ' Tapal is in practice mode, so nothing is really posted.'),
    pill(expires ? 'Connect again' : `Connect ${name}`, () => connect(''), expires ? '' : 'primary'), expires > 0 && pill('Disconnect', forget)];
}
const STATE = { ok: 'works', fix: 'needs a fix', off: 'not set up' };
async function checkSetup() {
  toast('Checking…', '', null, 60);
  try {
    const r = await api('POST', '/check');
    bar.replaceChildren();
    apply(r.state);
    sheet('Setup check', r.found.map(f => h('div', { class: 'todo' }, h('strong', {}, `${f.name}: ${STATE[f.state]}`), h('p', {}, f.say))), cancel());
  } catch (e) { tell(e); }
}
const spentSay = () => `${usd(xCosts.spent)} of ${usd(xCosts.cap)} this month.`;
async function saveLimit() {
  apply((await api('POST', '/settings/x-limit', { limit: $('s-limit').valueAsNumber })).state);
  $('s-limit').defaultValue = $('s-limit').value;
  $('s-spent').textContent = spentSay();
}
const xSection = () => [h('h3', {}, 'X costs'), h('p', { id: 's-spent' }, spentSay()),
  h('p', {}, "This is Tapal's own estimate. The console of X has the real figure. Posts that would go over your limit are stopped. With a limit of 0, nothing goes out on X.", ACC.x.hand && ' You post on X by hand, so it costs nothing.', !live && ' Tapal is in practice mode, so posts cost nothing. Connecting X costs about $0.01.'),
  h('label', { class: 'field' }, 'Monthly limit in dollars', h('input', { id: 's-limit', type: 'number', inputmode: 'decimal', min: 0, max: 10000, step: 0.01, value: (xCosts.cap / 1e6).toFixed(2), onchange: () => { if ($('s-limit').checkValidity() && $('s-limit').value) saveLimit().then(() => toast('Saved.', '', null, 2), tell); } }))];
function reminder(what, name, say) {
  const box = h('input', { type: 'checkbox', checked: remind[what], disabled: !alerts && !remind[what], onchange: async () => {
    try { apply((await api('POST', '/settings/reminder', { what, on: box.checked })).state); toast(box.checked ? 'Reminder is on.' : 'Reminder is off.', null, null, 2); } catch (e) { box.checked = !box.checked; tell(e); }
  } });
  return h('label', { class: 'pick' }, box, h('span', {}, h('b', {}, name), h('small', {}, say)));
}
const reminders = () => [h('h3', {}, 'Reminders'), h('p', {}, 'They go where your alerts go, and never say what is in a post or a note.'),
  h('div', { class: 'picks' }, reminder('comments', 'Answer comments', 'An hour after a post is out'), reminder('notes', 'Read your notes', 'In the morning, when an idea with notes has posts that day'))];
const waitingFor = id => posts.filter(p => p.status !== 'draft' && p.targets[id]?.status === 'scheduled').length;
const lost = (id, n = waitingFor(id)) => n ? `${n} planned ${n === 1 ? 'post does' : 'posts do'} not go out there any more. ` : '';
// Asks first, as planned posts lose this place.
function disconnect(id, path, name) {
  sheet(`Disconnect ${name}?`, h('p', {}, `${lost(id)}What is already posted stays online. You can connect again at any time.`),
    pill('Disconnect', async () => { try { apply((await api('DELETE', path)).state); settings(); toast(`${name} is disconnected. Nothing waits to go out there any more.`); } catch (e) { try { apply((await api('GET', '/state')).state); settings(); } catch {} tell(e); } }),
    pill('Keep it connected', () => account(id), 'primary'));
}
const HELP = { fb: 'facebook', ig: 'instagram', th: 'threads', x: 'x', li: 'linkedin', lp: 'a-linkedin-page', yt: 'youtube' };
const titleOf = id => id === 'fb' ? 'Facebook Page' : ACC[id].name;
const account = id => sheet(titleOf(id), id in DOOR ? login(id) : meta(id), h('a', { class: 'link', href: `/guide#preparing-${HELP[id]}` }, 'Help with this step'), cancel());
const accountsPage = () => [h('ul', { class: 'rows' }, Object.keys(ACC).map(id => {
  const { expires, who, hand } = ACC[id], ended = expires && expires < Date.now();
  return h('li', {}, h('button', { type: 'button', onclick: () => account(id) }, badge(id), h('span', {}, h('b', {}, titleOf(id)), h('small', {}, ended ? 'The login has ended' : expires ? who : hand ? 'You post by hand, for free' : 'Not connected'), expires > 0 && ACC[id].measureError && h('small', { class: 'why' }, ACC[id].measureError)),
    h('span', { class: `tag ${ended ? 'bad' : expires || hand ? 'good' : 'do'}` }, ended ? 'Connect again' : expires ? '✓ Connected' : hand ? '✓ By hand' : 'Connect')));
}))];
// Every change here is kept right away, one after another.
let keeping = Promise.resolve();
function timesTab() {
  const zones = [...new Set([zone, hereZone(), ...Intl.supportedValuesOf('timeZone')])].sort(), away = h('p', { class: 'quote' });
  // Only what changed is sent, so another open window is not undone.
  const keep = (id, el) => { keeping = keeping.then(async () => {
    if (el?.validity.badInput) return; // still being typed
    try { apply((await api('POST', '/settings', id ? { zone, usual: { [id]: el.value } } : { zone: pick.value, usual: {} })).state); tellAway(); toast('Saved.', '', null, 2); } catch (e) { tell(e); }
  }); };
  const pick = h('select', { id: 's-zone', onchange: () => keep() }, zones.map(z => h('option', { value: z, selected: z === zone }, place(z))));
  const times = offered().map(id => [id, h('input', { type: 'time', class: ACC[id].usual ? '' : 'unset', oninput: e => e.target.classList.toggle('unset', !e.target.value), value: ACC[id].usual || '', 'aria-label': `Usual time for ${ACC[id].name}`, onchange: e => keep(id, e.target) })]);
  const tellAway = () => { away.textContent = awayOn(now()) ? `This computer is in ${place(hereZone())}. Usual times and imports follow the zone above. The calendar shows this computer's time.` : ''; away.hidden = !away.textContent; };
  tellAway();
  return [h('p', {}, 'New posts start at these times, so you pick less each time. An empty one means 9:00.'),
    h('div', { class: 'usual' }, times.map(([id, el]) => h('label', {}, badge(id), h('span', {}, ACC[id].name), el))),
    h('label', { class: 'field' }, 'Time zone', pick), away];
}
const alertsTab = () => [h('p', {}, alerts ? '✓ Alerts are on. Tapal writes to you when a post needs you.' : 'Alerts are off. Tapal can write to your phone when a post fails or needs you.'),
  alerts || Object.values(remind).some(Boolean) ? reminders() : h('a', { class: 'pill', href: '/guide#getting-alerts-on-your-phone' }, 'Set up alerts')];
const otherTab = () => [h('h3', {}, 'Saved texts'), h('p', {}, 'Hashtags, an address or a signature, to add while you write.'), pill('Manage saved texts', savedSheet),
  h('h3', {}, 'Does everything work?'), h('p', {}, 'Tests your keys and logins, and sends a test alert.'), pill('Check setup', checkSetup),
  !ACC.x.hand && xSection()];
// An AI app of the user plans posts with a key of its own.
const aiTab = () => [h('p', {}, ai.on ? `✓ An AI app can plan posts for you. ${ai.used ? `Last here: ${when(new Date(ai.used))}.` : 'It has not been here yet.'}` : 'Ask the AI app you already use to write and schedule your posts here. Tapal needs no AI of its own, and costs nothing extra.'),
  h('p', {}, `It can see your posts${ai.drafts ? ' and write drafts. It cannot schedule' : ', write drafts, and schedule or stop them. It cannot delete'} anything, post right away, or reach your accounts.`),
  ai.on && aiDrafts(),
  h('div', { class: 'ask' }, ai.on ? [pill('Make a new key', () => sheet('Make a new key?', h('p', {}, 'The app you connected before stops working until it has the new key.'), pill('Make a new key', () => aiKey(true), 'primary'), cancel())), pill('Turn it off', () => aiKey(false))] : pill('Connect an AI app', () => aiKey(true)),
  h('a', { class: 'link', href: '/guide#planning-with-an-ai-app' }, 'How this works'))];
function aiDrafts() {
  const box = h('input', { type: 'checkbox', checked: ai.drafts, onchange: async () => {
    try { apply((await api('POST', '/settings/ai/drafts', { only: box.checked })).state); show('settings'); toast(box.checked ? 'It only writes drafts now. You schedule them.' : 'It can schedule posts now.'); } catch (e) { box.checked = !box.checked; tell(e); }
  } });
  return h('div', { class: 'picks' }, h('label', { class: 'pick' }, box, h('span', {}, h('b', {}, 'Only drafts'), h('small', {}, 'You read and schedule each post yourself'))));
}
async function aiKey(on) {
  try {
    const { state, key, address } = await api('POST', '/settings/ai', { on });
    apply(state);
    show('settings');
    if (!on) return toast('It is off. No AI app can reach Tapal any more.');
    const row = (name, text) => {
      const box = h('input', { readonly: true, value: text, onfocus: () => box.select() });
      const did = pill('Copy', async () => { const ok = await copyWords(text); if (ok) did.textContent = 'Copied'; else if (ok === false) { box.focus(); toast('Your browser did not copy it. Select the text and copy it yourself.'); } });
      did.setAttribute('aria-label', `Copy the ${name.toLowerCase()}`);
      return h('div', { class: 'copy' }, h('label', { class: 'field' }, name, box), did);
    };
    sheet('Connect your AI app', h('p', {}, 'In the app, add an MCP server or a custom connector. Give it these two:'),
      row('Address', address), row('Key', key), row('Header, if it asks for one', `Authorization: Bearer ${key}`),
      h('p', {}, 'Tapal shows the key only now. Whoever has it can plan posts for you, so give it to nobody else.'),
      address.startsWith('http://localhost') && h('p', {}, 'This Tapal is on your computer, so only apps that run on this computer can reach it.'),
      address.startsWith('http://') && !address.startsWith('http://localhost') && h('p', { class: 'why' }, 'This address has no https, so others on the way can read the key. Use it only in a network you trust.'), pill('Done', () => $('sheet').close(), 'primary'));
  } catch (e) { tell(e); }
}
const settingsPage = () => [h('form', { class: 'phone', method: 'post', action: '/logout' }, h('button', { type: 'button', class: 'pill theme', role: 'switch', 'aria-label': 'Dark mode', 'aria-checked': String(isDark()) }, h('span', {}, 'Light'), h('i'), h('span', {}, 'Dark')), h('a', { class: 'pill', href: '/guide' }, 'Guide'), h('button', { class: 'pill' }, 'Log out')), // the menu has no room for them on a phone
  ...[['Usual posting times', timesTab], ['Alerts', alertsTab], ['AI app', aiTab], ['Tools', otherTab]].map(([name, body]) => h('section', { class: 'box' }, h('h2', {}, name), body()))];
// Where every way to connect ends.
function settings() {
  $('sheet').close();
  show('accounts');
}
