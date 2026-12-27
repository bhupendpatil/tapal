'use strict';
// The accounts, and small helpers for building the page and for dates.

const ACC = {
  fb: { mark: 'f', name: 'Facebook', who: 'Fern & Kiln', limit: 63206 },
  ig: { mark: 'ig', name: 'Instagram', who: '@fernandkiln', limit: 2200 },
  th: { mark: '@', name: 'Threads', who: '@fernandkiln', limit: 500 },
  x: { mark: 'X', name: 'X', who: '@fernandkiln', limit: 280 },
  li: { mark: 'in', name: 'LinkedIn profile', who: 'Maya Rao', limit: 3000 },
  lp: { mark: 'co', name: 'LinkedIn Page', who: 'Fern & Kiln Studio', limit: 3000 },
  yt: { mark: 'YT', name: 'YouTube', who: 'Fern & Kiln', limit: 5000 },
};
let live = false; // posts for real
// Only connected accounts are offered. While practising without one, all of them are, so Tapal can be tried out.
const offered = () => { const all = Object.keys(ACC), on = all.filter(id => ACC[id].expires || ACC[id].hand); return live || on.some(id => ACC[id].expires) ? on : all; };
const picks = ids => { const on = ids.filter(id => offered().includes(id)); return on.length || !ids.length ? on : offered().slice(0, 1); };
const linked = id => id === 'li' || id === 'lp';
const chains = id => id === 'th' || id === 'x' && !!ACC.x.hand; // can have a post in several parts
const $ = id => document.getElementById(id);

// Strings become text nodes, so user text can never turn into markup.
function h(tag, props = {}, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(props)) {
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (v !== false && v != null) el.setAttribute(k, v === true ? '' : v);
  }
  el.append(...kids.flat(2).filter(k => k != null && k !== false));
  return el;
}
const pill = (label, onclick, cls = '') => h('button', { type: 'button', class: 'pill ' + cls, onclick }, label);
const link = (label, onclick) => h('button', { type: 'button', class: 'link', onclick }, label);

/* Dates */
const now = () => new Date();
const plus = (d, n) => new Date(d.getFullYear(), d.getMonth(), d.getDate() + n, d.getHours(), d.getMinutes());
const at = (n, hr, m = 0) => { const d = plus(now(), n); d.setHours(hr, m, 0, 0); return d; };
const key = d => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, 0)}-${String(d.getDate()).padStart(2, 0)}`;
const same = (a, b) => key(a) === key(b);
const forTime = new Intl.DateTimeFormat([], { hour: 'numeric', minute: '2-digit' }), forDay = {}; // kept, as making one is slow
const clock = d => forTime.format(d);
const hm = d => `${String(d.getHours()).padStart(2, 0)}:${String(d.getMinutes()).padStart(2, 0)}`;
const fmt = (d, o) => (forDay[JSON.stringify(o)] ??= new Intl.DateTimeFormat('en-GB', o)).format(d);
const dayName = d => same(d, now()) ? 'Today' : same(d, at(1, 0)) ? 'Tomorrow' : same(d, at(-1, 0)) ? 'Yesterday' : fmt(d, { weekday: 'long', day: 'numeric', month: 'long' });
const when = d => `${dayName(d)}, ${clock(d)}`;
const setDay = (d, day) => new Date(day.getFullYear(), day.getMonth(), day.getDate(), d.getHours(), d.getMinutes());
const soon = () => { const d = new Date(Date.now() + 36e5); d.setMinutes(d.getMinutes() < 30 ? 30 : 60, 0, 0); return d; };
// What a clock on the wall in that zone shows, as if it were UTC.
const wall = (t, zone) => Date.parse(new Date(t).toLocaleString('sv-SE', { timeZone: zone }).replace(' ', 'T') + 'Z');
// The moment when a clock in that zone shows this time on this day. Twice, for days when the clocks change.
function zoned(day, time, zone) {
  const want = Date.parse(`${day}T${time}Z`), guess = want - (wall(want, zone) - want);
  return new Date(want - (wall(guess, zone) - guess));
}
const hereZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;
let zone = hereZone(), zoneKnown = false;
const awayOn = d => wall(d.getTime(), zone) !== wall(d.getTime(), hereZone()) && d;
// The usual time that falls on this day here. In a zone far away, it can be the day before or after there.
const usualOn = (id, day) => ACC[id].usual ? [0, -1, 1].map(n => zoned(key(plus(new Date(day + 'T12:00'), n)), ACC[id].usual, zone)).find(t => key(t) === day) || zoned(day, ACC[id].usual, zone) : null;
const nine = () => at(0, 9) > now() ? at(0, 9) : at(1, 9); // what an empty usual time means
const nextUsual = (acc = picks(lastAcc)) => [0, 1].flatMap(n => acc.map(id => usualOn(id, key(at(n, 0))))).find(d => d > now());
function slot(day) {
  const usual = picks(lastAcc).map(id => usualOn(id, key(day))).find(Boolean), d = usual || setDay(at(0, 9), day);
  return d < now() && same(day, now()) ? soon() : d;
}
