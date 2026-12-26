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
};
const LOGIN = {
  connected: id => `${ACC[id].name} is connected as ${ACC[id].who}.`,
  choose: null, // asks instead
  cancelled: id => `${DOOR[id].on} was not connected, because you cancelled.`,
  expired: id => `That login took too long or was already used. Connect ${DOOR[id].on} again.`,
  other: id => `That is a different ${DOOR[id].on} ${DOOR[id].what}. Disconnect ${ACC[id].who} first.`,
  none: id => id === 'lp' ? 'This LinkedIn account may not post to any Page. Log in as an admin of your Page.' : `${DOOR[id].on} did not give every permission. Connect again, and allow everything it asks for.`,
  failed: id => `${DOOR[id].on} could not be connected. Try again. Tapal's log has the details.`,
};
function login(id) {
  const { who, expires } = ACC[id], d = DOOR[id], ended = expires && expires < Date.now(), day = fmt(new Date(expires), { day: 'numeric', month: 'long' });
  const connect = async () => { try { const r = await api('POST', d.at); if (r.paste) paste(id, r.url); else location = r.url; } catch (e) { tell(e); } };
  const forget = async () => { try { apply((await api('DELETE', d.at)).state); settings(); toast(`${d.it} is disconnected. Nothing waits to go out there any more.`); } catch (e) { tell(e); } };
  return [h('h3', {}, d.title),
    h('p', {}, !expires ? ACC[id].hand ? 'You post here by hand.' : 'Not connected.' : ended ? `The login of ${who} ended on ${day}. Connect again.` : `Connected as ${who}. ${d.renews ? `Lasts until ${day}, and Tapal renews it by itself.` : `Log in again by ${day}.`}`, !live && ' Tapal is in practice mode, so nothing is really posted.'),
    pill(expires ? 'Connect again' : d.button, connect), expires > 0 && pill('Disconnect', forget), id === 'x' && !expires && byHand()];
}
// X charges for posts from apps, but not for its links that open with the text filled in.
function byHand() {
  const box = h('input', { id: 's-hand', type: 'checkbox', checked: ACC.x.hand, onchange: async () => {
    try { apply((await api('POST', '/settings/x-by-hand', { on: box.checked })).state); settings(); toast(box.checked ? 'You can now plan posts for X.' : 'X is off. Nothing waits to go out there any more.'); } catch (e) { box.checked = !box.checked; tell(e); }
  } });
  return h('div', { class: 'picks' }, h('label', { class: 'pick' }, box, h('span', {}, h('b', {}, 'Post on X by hand, for free'), h('small', {}, `At the planned time, Tapal opens X with your text filled in, and you press Post.${alerts ? ' An alert tells you when.' : ' Set up alerts to hear when it is time.'}`))));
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
    } catch (e) { tell(e); }
  };
  const forget = async () => { try { apply((await api('DELETE', path)).state); settings(); toast(`${name} is disconnected. Nothing waits to go out there any more.`); } catch (e) { tell(e); } };
  return [h('h3', {}, id === 'fb' ? 'Facebook Page' : name),
    h('p', {}, !expires ? 'Not connected.' : ended ? `The login of ${who} has ended. Put a new token in .env, restart Tapal and connect again.` : `Connected as ${who}.${forever ? '' : ` The token ends on ${fmt(new Date(expires), { day: 'numeric', month: 'long' })}.`}`, !live && ' Tapal is in practice mode, so nothing is really posted.'),
    pill(expires ? 'Connect again' : `Connect ${name}`, () => connect('')), expires > 0 && pill('Disconnect', forget)];
}
const STATE = { ok: 'works', fix: 'needs a fix', off: 'not set up' };
async function checkSetup() {
  toast('Checking…', '', null, 60);
  try {
    const r = await api('POST', '/check');
    bar.replaceChildren();
    apply(r.state);
    if ($('sheet').open) sheet('Setup check', r.found.map(f => h('div', { class: 'todo' }, h('strong', {}, `${f.name}: ${STATE[f.state]}`), h('p', {}, f.say))), pill('Back to Settings', settings), cancel());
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
  h('label', { class: 'field' }, 'Monthly limit in dollars', h('input', { id: 's-limit', type: 'number', inputmode: 'decimal', min: 0, max: 10000, step: 0.01, value: (xCosts.cap / 1e6).toFixed(2) })),
  pill('Save limit', () => saveLimit().then(() => toast('Limit saved.'), tell))];
function reminder(what, name, say) {
  const box = h('input', { type: 'checkbox', checked: remind[what], disabled: !alerts && !remind[what], onchange: async () => {
    try { apply((await api('POST', '/settings/reminder', { what, on: box.checked })).state); toast(box.checked ? 'Reminder is on.' : 'Reminder is off.', null, null, 2); } catch (e) { box.checked = !box.checked; tell(e); }
  } });
  return h('label', { class: 'pick' }, box, h('span', {}, h('b', {}, name), h('small', {}, say)));
}
const reminders = () => [h('h3', {}, 'Reminders'),
  alerts ? h('p', {}, 'They go where your alerts go, and never say what is in a post or a note.')
    : h('p', { id: 's-no-alerts' }, 'Reminders need an address to go to, and there is none yet. Put one in .env after TAPAL_ALERT_URL, and restart Tapal. ', h('a', { class: 'link', href: '/guide#getting-alerts-on-your-phone' }, 'See how')),
  h('div', { class: 'picks' }, reminder('comments', 'Answer comments', 'An hour after a post is out'), reminder('notes', 'Read your notes', 'In the morning, when an idea with notes has posts that day'))];
function settings() {
  const zones = [...new Set([zone, hereZone(), ...Intl.supportedValuesOf('timeZone')])].sort();
  const pick = h('select', { id: 's-zone' }, zones.map(z => h('option', { value: z, selected: z === zone }, place(z))));
  const times = offered().map(id => [id, h('input', { type: 'time', value: ACC[id].usual || '', 'aria-label': `Usual time for ${ACC[id].name}` })]);
  const was = pick.value;
  const leave = f => () => pick.value !== was || $('s-limit').value !== $('s-limit').defaultValue || times.some(([id, el]) => el.value !== (ACC[id].usual || '') || el.validity.badInput) ? toast('You changed a setting. Tap Save first.') : f();
  sheet('Settings',
    h('label', { class: 'field' }, 'Time zone', pick),
    awayOn(now()) && h('p', {}, `This computer is in ${place(hereZone())}. Usual times and imports follow the zone above. The calendar shows this computer's time.`),
    times.length > 0 && [h('h3', {}, 'Usual posting times'), h('p', {}, 'New posts start at this time, and so do imported posts that have none. Leave one empty for 9:00.'),
    h('div', { class: 'usual' }, times.map(([id, el]) => h('label', {}, badge(id), h('span', {}, ACC[id].name), el)))],
    meta('fb'), meta('ig'), login('th'), login('x'), login('li'), login('lp'),
    xSection(),
    h('h3', {}, 'Saved texts'), h('p', {}, 'Hashtags, an address or a signature, to add while you write.'), pill('Manage saved texts', leave(savedSheet)),
    reminders(),
    h('h3', {}, 'Setup'), h('p', {}, 'Tests your keys and logins, and sends a test alert.'), pill('Check setup', leave(checkSetup)),
    pill('Save', async () => {
      if (times.some(([, el]) => el.validity.badInput)) return toast('Finish the time, or clear it.');
      try { if ($('s-limit').value !== $('s-limit').defaultValue || $('s-limit').validity.badInput) await saveLimit(); apply((await api('POST', '/settings', { zone: pick.value, usual: Object.fromEntries(times.map(([id, el]) => [id, el.value])) })).state); $('sheet').close(); toast('Settings saved.'); } catch (e) { tell(e); }
    }, 'primary'), cancel());
}
$('settings').onclick = settings;
