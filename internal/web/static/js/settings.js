'use strict';
// Settings.

// Browsers still use some old city names.
const CITY = { Calcutta: 'Kolkata', Katmandu: 'Kathmandu', Saigon: 'Ho Chi Minh City', Rangoon: 'Yangon', Kiev: 'Kyiv' };
const place = z => z.replace(/[^/]+$/, c => CITY[c] || c).replace(/_/g, ' ').replaceAll('/', ', ');
// What LinkedIn sent the user back with, for the profile and for the Page.
const LOGIN = {
  connected: id => `${ACC[id].name} is connected as ${ACC[id].who}.`,
  choose: null, // asks instead
  cancelled: () => 'LinkedIn was not connected, because you cancelled.',
  expired: () => 'That login took too long or was already used. Connect LinkedIn again.',
  other: id => `That is a different LinkedIn ${id === 'lp' ? 'Page' : 'account'}. Disconnect ${ACC[id].who} first.`,
  none: () => 'This LinkedIn account may not post to any Page. Log in as an admin of your Page.',
  failed: () => 'LinkedIn could not be connected. Try again. Tapal\'s log has the details.',
};
const LINKEDIN = { li: '/connect/linkedin', lp: '/connect/linkedin-page' };
function linkedin(id) {
  const { who, expires } = ACC[id], ended = expires && expires < Date.now(), day = fmt(new Date(expires), { day: 'numeric', month: 'long' }), page = id === 'lp';
  const connect = async () => { try { location = (await api('POST', LINKEDIN[id])).url; } catch (e) { tell(e); } };
  const forget = async () => { try { apply((await api('DELETE', LINKEDIN[id])).state); settings(); toast(`${page ? 'Your LinkedIn Page' : 'LinkedIn'} is disconnected. Nothing waits to go out there any more.`); } catch (e) { tell(e); } };
  return [h('h3', {}, page ? 'LinkedIn Page' : 'LinkedIn profile'),
    h('p', {}, !expires ? 'Not connected.' : ended ? `The login of ${who} ended on ${day}. Connect again.` : `Connected as ${who}. Log in again by ${day}.`, !live && ' Tapal is in practice mode, so nothing is really posted.'),
    pill(expires ? 'Connect again' : page ? 'Connect LinkedIn Page' : 'Connect LinkedIn', connect), expires > 0 && pill('Disconnect', forget)];
}
async function choosePage(page = '') {
  try {
    const r = await api('POST', LINKEDIN.lp + '/choose', { page });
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
function settings() {
  const zones = [...new Set([zone, hereZone(), ...Intl.supportedValuesOf('timeZone')])].sort();
  const pick = h('select', { id: 's-zone' }, zones.map(z => h('option', { value: z, selected: z === zone }, place(z))));
  const times = offered().map(id => [id, h('input', { type: 'time', value: ACC[id].usual || '', 'aria-label': `Usual time for ${ACC[id].name}` })]);
  sheet('Settings',
    h('label', { class: 'field' }, 'Time zone', pick),
    awayOn(now()) && h('p', {}, `This computer is in ${place(hereZone())}. Usual times and imports follow the zone above. The calendar shows this computer's time.`),
    times.length > 0 && [h('h3', {}, 'Usual posting times'), h('p', {}, 'New posts start at this time, and so do imported posts that have none. Leave one empty for 9:00.'),
    h('div', { class: 'usual' }, times.map(([id, el]) => h('label', {}, badge(id), h('span', {}, ACC[id].name), el)))],
    meta('fb'), meta('ig'), linkedin('li'), linkedin('lp'),
    h('h3', {}, 'Setup'), h('p', {}, 'Tests your keys and logins, and sends a test alert.'), pill('Check setup', checkSetup),
    pill('Save', async () => {
      if (times.some(([, el]) => el.validity.badInput)) return toast('Finish the time, or clear it.');
      try { apply((await api('POST', '/settings', { zone: pick.value, usual: Object.fromEntries(times.map(([id, el]) => [id, el.value])) })).state); $('sheet').close(); toast('Settings saved.'); } catch (e) { tell(e); }
    }, 'primary'), cancel());
}
$('settings').onclick = settings;
