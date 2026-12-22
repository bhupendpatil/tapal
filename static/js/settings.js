'use strict';
// Settings.

// Browsers still use some old city names.
const CITY = { Calcutta: 'Kolkata', Katmandu: 'Kathmandu', Saigon: 'Ho Chi Minh City', Rangoon: 'Yangon', Kiev: 'Kyiv' };
const place = z => z.replace(/[^/]+$/, c => CITY[c] || c).replace(/_/g, ' ').replaceAll('/', ', ');
function settings() {
  const zones = [...new Set([zone, hereZone(), ...Intl.supportedValuesOf('timeZone')])].sort();
  const pick = h('select', { id: 's-zone' }, zones.map(z => h('option', { value: z, selected: z === zone }, place(z))));
  const times = Object.entries(ACC).map(([id, a]) => [id, h('input', { type: 'time', value: a.usual || '', 'aria-label': `Usual time for ${a.name}` })]);
  sheet('Settings',
    h('label', { class: 'field' }, 'Time zone', pick),
    awayOn(now()) && h('p', {}, `This computer is in ${place(hereZone())}. Usual times and imports follow the zone above. The calendar shows this computer's time.`),
    h('h3', {}, 'Usual posting times'), h('p', {}, 'New posts start at this time, and so do imported posts that have none. Leave one empty for 9:00.'),
    h('div', { class: 'usual' }, times.map(([id, el]) => h('label', {}, badge(id), h('span', {}, ACC[id].name), el))),
    pill('Save', async () => {
      if (times.some(([, el]) => el.validity.badInput)) return toast('Finish the time, or clear it.');
      try { apply((await api('POST', '/settings', { zone: pick.value, usual: Object.fromEntries(times.map(([id, el]) => [id, el.value])) })).state); $('sheet').close(); toast('Settings saved.'); } catch (e) { tell(e); }
    }, 'primary'), cancel());
}
$('settings').onclick = settings;
