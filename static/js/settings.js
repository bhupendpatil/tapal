'use strict';
// Settings.

// Browsers still use some old city names.
const CITY = { Calcutta: 'Kolkata', Katmandu: 'Kathmandu', Saigon: 'Ho Chi Minh City', Rangoon: 'Yangon', Kiev: 'Kyiv' };
const place = z => z.replace(/[^/]+$/, c => CITY[c] || c).replace(/_/g, ' ').replaceAll('/', ', ');
const LOGIN = {
  connected: () => `LinkedIn is connected as ${ACC.li.who}.`,
  cancelled: () => 'LinkedIn was not connected, because you cancelled.',
  expired: () => 'That login took too long or was already used. Connect LinkedIn again.',
  other: () => `That is a different LinkedIn account. Disconnect ${ACC.li.who} first.`,
  failed: () => 'LinkedIn could not be connected. Try again. Tapal\'s log has the details.',
};
function linkedin() {
  const { who, expires } = ACC.li, ended = expires && expires < Date.now(), day = fmt(new Date(expires), { day: 'numeric', month: 'long' });
  const connect = async () => { try { location = (await api('POST', '/connect/linkedin')).url; } catch (e) { tell(e); } };
  const forget = async () => { try { apply((await api('DELETE', '/connect/linkedin')).state); settings(); toast('LinkedIn is disconnected.'); } catch (e) { tell(e); } };
  return [h('h3', {}, 'LinkedIn profile'),
    h('p', {}, !expires ? 'Not connected.' : ended ? `The login of ${who} ended on ${day}. Connect again.` : `Connected as ${who}. Log in again by ${day}.`, ' Tapal only practises for now, so nothing is really posted.'),
    pill(expires ? 'Connect again' : 'Connect LinkedIn', connect), expires > 0 && pill('Disconnect', forget)];
}
function settings() {
  const zones = [...new Set([zone, hereZone(), ...Intl.supportedValuesOf('timeZone')])].sort();
  const pick = h('select', { id: 's-zone' }, zones.map(z => h('option', { value: z, selected: z === zone }, place(z))));
  const times = Object.entries(ACC).map(([id, a]) => [id, h('input', { type: 'time', value: a.usual || '', 'aria-label': `Usual time for ${a.name}` })]);
  sheet('Settings',
    h('label', { class: 'field' }, 'Time zone', pick),
    awayOn(now()) && h('p', {}, `This computer is in ${place(hereZone())}. Usual times and imports follow the zone above. The calendar shows this computer's time.`),
    h('h3', {}, 'Usual posting times'), h('p', {}, 'New posts start at this time, and so do imported posts that have none. Leave one empty for 9:00.'),
    h('div', { class: 'usual' }, times.map(([id, el]) => h('label', {}, badge(id), h('span', {}, ACC[id].name), el))),
    linkedin(),
    pill('Save', async () => {
      if (times.some(([, el]) => el.validity.badInput)) return toast('Finish the time, or clear it.');
      try { apply((await api('POST', '/settings', { zone: pick.value, usual: Object.fromEntries(times.map(([id, el]) => [id, el.value])) })).state); $('sheet').close(); toast('Settings saved.'); } catch (e) { tell(e); }
    }, 'primary'), cancel());
}
$('settings').onclick = settings;
