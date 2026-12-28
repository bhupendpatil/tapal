'use strict';

/* Previews. Close to the real thing, using our own simple icons. */
const ICON = {
  heart: 'M12 20s-7.5-4.6-7.5-10.2A4.1 4.1 0 0 1 12 7.300a4.100 4.100 0 0 1 7.500 2.500C19.500 15.400 12 20 12 20z',
  thumb: 'M7 11v9H4v-9zm0 0 4-8c2 0 3 1.300 2.600 3L13 9h6l-1.600 11H7',
  talk: 'M12 4a8 8 0 1 0 4.200 14.800L20 20l-1.200-3.600A8 8 0 0 0 12 4z',
  again: 'm4 9 3-3 3 3M7 6v9a3 3 0 0 0 3 3h3m7-3-3 3-3-3m3 3V9a3 3 0 0 0-3-3h-3',
  share: 'm13 5 7 6-7 6v-4c-5 0-8 1.500-9 5 0-5 3-9 9-9.500z',
  camera: 'M8 4h8a4 4 0 0 1 4 4v8a4 4 0 0 1-4 4H8a4 4 0 0 1-4-4V8a4 4 0 0 1 4-4zm4 4.500a3.500 3.500 0 1 0 0 7 3.500 3.500 0 1 0 0-7zm4.700-1.200v.01',
  office: 'M5 20V4h9v16m0-10h5v10M3 20h18M8 8h3m-3 4h3m-3 4h3',
  play: 'M3 6.500h18v11H3zM10 9.500v5l4.500-2.500z',
  plus: 'M12 5v14M5 12h14',
  menu: 'M4 5h16v14H4zM10 5v14m7-9-2 2 2 2',
  calendar: 'M4 6h16v14H4zM4 10h16M8 3v4m8-4v4',
  clock: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2',
  person: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4 21c0-4 4-6 8-6s8 2 8 6',
  sliders: 'M4 7h9m5 0h2M4 17h3m5 0h8M15.500 9.500a2.500 2.500 0 1 0 0-5 2.500 2.500 0 0 0 0 5zM9.500 19.500a2.500 2.500 0 1 0 0-5 2.500 2.500 0 0 0 0 5z',
  help: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9.500 9.500a2.500 2.500 0 1 1 3.500 2.300c-.7.4-1 .9-1 1.700M12 17v.01',
  folder: 'M3 6h6l2 2h10v11H3z',
  out: 'M10 4H5v16h5M15 8l4 4-4 4m4-4H10',
  send: 'M4 11 20 4l-6 16-3-7z',
};
function icon(name) {
  const ns = 'http://www.w3.org/2000/svg', svg = document.createElementNS(ns, 'svg'), path = document.createElementNS(ns, 'path');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('class', 'icon');
  svg.setAttribute('aria-hidden', 'true');
  path.setAttribute('d', ICON[name]);
  svg.append(path);
  return svg;
}
const sign = id => ({ ig: icon('camera'), lp: icon('office'), yt: icon('play') })[id] || ACC[id].mark; // letters alone do not say Instagram or a company
const row = (...items) => h('div', { class: 'acts', 'aria-hidden': 'true' }, items.map(([i, label]) => h('span', {}, icon(i), label)));
const KIND = { reel: 'Reel', story: 'Story' };
const kindOf = (id, o) => (id === 'fb' || id === 'ig') && KIND[o?.kind] || '';
// The photos LinkedIn can show as a carousel. carousel.go decides the same way.
const slides = list => list.length > 1 && list.every(m => m.kind === 'image' && !/\.gif$/.test(m.url));
const swipes = (id, o, list) => linked(id) && !!o?.carousel && slides(list);
const covers = id => id !== 'th' && id !== 'x'; // the platforms that take a cover for a video
const SEEN = { unlisted: 'Only people with the link', private: 'Only you' }; // on YouTube
const quiet = (id, o) => id === 'yt' && !!(o?.kids || o?.visible === 'private'); // such a video has no comments
const REPLIERS = { following: 'Only people you follow can reply', followers: 'Only your followers can reply', mentioned: 'Only people you mention can reply', verified: 'Only verified accounts can reply' };
const takesAI = (id, o, list) => id === 'th' || id === 'x' || id === 'yt' || (id === 'ig' ? o?.kind !== 'story' : id === 'fb' && (o?.kind === 'reel' || (o?.kind === 'story') === (list[0]?.kind === 'video')));
// Instagram shows a picture whole, from 4:5 to 1.91:1, and gives all files of a post the shape of the first one.
const shapes = new Map(); // by address, so a preview that is drawn again does not jump
function shaped(id, box, list) {
  const m = list[0], el = box.querySelector('img, video'), lone = m.kind === 'video' && list.length === 1;
  const put = () => shapes.has(m.url) && box.style.setProperty('--shape', id === 'ig' ? Math.min(1.91, Math.max(lone ? 9 / 16 : .8, shapes.get(m.url))) : shapes.get(m.url));
  el?.addEventListener(m.kind === 'video' ? 'loadedmetadata' : 'load', () => {
    const wide = el.naturalWidth || el.videoWidth, high = el.naturalHeight || el.videoHeight;
    if (wide && high) { shapes.set(m.url, wide / high); put(); }
  });
  put();
  return box;
}
function shots(id, list, alt, options) {
  if (id === 'x' && joins(options, list)) {
    const job = join(list);
    if (job.one) [list, alt] = [[job.one], { [job.one.id]: altTogether({ alt }, list) }];
    else job.then(() => { if ($('composer').open) { document.querySelector('.look').dataset.key = ''; look(); } }, () => {});
  }
  if (!list.length) return (id === 'ig' || id === 'yt') && h('div', { class: 'shots blank' }, id === 'yt' ? 'Your video goes here' : 'Your photo or video goes here');
  const slide = ['ig', 'th'].includes(id) && list.length > 1 || swipes(id, options, list), shown = slide ? list : list.slice(0, 4);
  const box = h('div', { class: `shots ${slide ? 'slide' : 'n' + shown.length}`, tabindex: slide ? '0' : null, role: 'group', 'aria-label': `${list.length} attached` },
    shown.map((m, i) => h('div', {}, m.gone ? pic(m) : m.kind === 'video' ? h('video', { src: m.url + '#t=0.001', poster: covers(id) && !files.get(options?.cover)?.gone && files.get(options?.cover)?.url, controls: true, playsinline: true, preload: 'metadata' }) : m.kind === 'pdf' ? h('iframe', { src: m.url + '#toolbar=0&navpanes=0&view=FitH', title: m.name }) : pic(m, altOf({ alt }, m), true), !slide && i === 3 && list.length > 4 && h('b', { class: 'plus' }, `+${list.length - 4}`))));
  return slide || id === 'ig' ? shaped(id, box, list) : box;
}
// What Facebook and LinkedIn show for a web address. Facebook reads the page itself.
function linkCard(id, o, list) {
  if (!takesLink(id) || !o?.link || list.length || linked(id) && o.poll) return;
  const cover = linked(id) && files.get(o.cover);
  return h('div', { class: 'card-link' }, cover && pic(cover, '', true), h('p', { class: 'doc' }, linked(id) ? o.title?.trim() || 'Your title' : 'Facebook adds the title and picture of the page'), h('small', { class: 'site' }, hostOf(o.link) || 'example.com'));
}
const DAYS = { 1: '1 day', 3: '3 days', 7: '1 week', 14: '2 weeks' };
const pollView = (id, o, list) => id in POLL && o?.poll && !list.length && h('div', { class: 'poll' }, linked(id) && h('strong', {}, o.poll.question?.trim() || 'Your question'),
  h('ul', {}, o.poll.choices.map((c, i) => h('li', {}, c.trim() || `Choice ${i + 1}`))), h('small', {}, `Runs for ${linked(id) ? DAYS[o.poll.days] : DAYS[1]}`));
// As Instagram says it: "fern and 2 others".
const folk = list => list.length > 2 ? `${list[0]} and ${list.length - 1} others` : list.join(' and ');
// How much of a text that is too long still fits.
function fitting(id, text) {
  const c = [...text];
  let lo = 0, hi = c.length;
  while (lo < hi) { const m = (lo + hi + 1) >> 1; if (size(id, c.slice(0, m).join('')) > ACC[id].limit) hi = m - 1; else lo = m; }
  return c.slice(0, lo).join('').length;
}
// A chain is shown as its parts, one under the other.
function postView(id, text, list, date, alt, comment, options, more = []) {
  if (!chains(id) || !more.length) return onePost(id, text, list, date, alt, comment, options);
  const all = [{ text, media: list }, ...more];
  return h('div', { class: 'chain' }, all.map((p, i) => onePost(id, p.text, p.media, date, alt, i === all.length - 1 ? comment : '', i ? { ai: options?.ai, onePicture: options?.onePicture } : options, `, part ${i + 1} of ${all.length}`)));
}
function onePost(id, text, list, date, alt, comment, options, part = '') {
  const kind = kindOf(id, options);
  const a = ACC[id], over = size(id, text) > a.limit, fits = over ? fitting(id, text) : text.length;
  const face = h('span', { class: 'face', 'aria-hidden': 'true' }, a.who.replace('@', '')[0]?.toUpperCase());
  const words = h('p', { class: !text ? 'say none' : text.length <= 85 && !text.includes('\n') ? 'say short' : 'say' }, text ? [text.slice(0, fits), over && h('mark', {}, text.slice(fits))] : 'Your words appear here.');
  const ai = options?.ai && takesAI(id, options, list) && 'AI label';
  const time = fmt(date, { day: 'numeric', month: 'short' }), media = shots(id, list, alt, options), under = [linkCard(id, options, list), pollView(id, options, list)], tagged = id === 'ig' && options?.people?.length > 0 && `With ${folk(options.people)}`;
  if (kind === 'Story') return h('article', { class: 'pv pv-story', 'data-p': id, 'aria-label': `${a.name} Story preview` }, h('header', {}, face, h('strong', {}, a.who), h('small', {}, ['Story', ai, tagged].filter(Boolean).join(' · '))), media || h('div', { class: 'shots blank' }, 'Your photo or video goes here'), h('p', { class: 'say', hidden: true }));
  const topic = id === 'th' && options?.topic ? ` › ${options.topic}` : '', title = (linked(id) && list[0]?.kind === 'pdf' || swipes(id, options, list)) && options?.title;
  const reply = h('div', { class: 'reply', hidden: !comment || quiet(id, options) }, face.cloneNode(true), h('p', {}, h('strong', {}, a.who), comment));
  const head = sub => h('header', {}, face, h('div', {}, h('strong', {}, id === 'ig' ? folk([a.who, ...(options?.collaborators || [])]) : a.who), (sub || kind) && h('small', {}, [kind, sub].filter(Boolean).join(' · '))));
  const who = REPLIERS[options?.replies] && h('small', {}, REPLIERS[options.replies]);
  const body = {
    fb: () => [head([time, 'Public', ai].filter(Boolean).join(' · ')), words, media, under, row(['thumb'], ['talk'], ['share'])],
    ig: () => [head([options?.paid && 'Paid partnership', ai, tagged].filter(Boolean).join(' · ')), media, row(['heart'], ['talk'], ['send']), h('div', { class: 'cap' }, h('strong', {}, a.who.replace('@', '')), ' ', words), h('small', { class: 'cap' }, time)],
    th: () => [face, h('div', { class: 'side' }, h('div', {}, h('strong', {}, a.who.replace('@', '')), h('small', {}, [topic + ' ' + time, ai].filter(Boolean).join(' · '))), words, media, under, who, row(['heart'], ['talk'], ['again'], ['send']))],
    x: () => [face, h('div', { class: 'side' }, h('div', {}, h('strong', {}, a.who.replace('@', '')), h('small', {}, [` ${a.who}`, time, options?.paid && 'Paid partnership', ai].filter(Boolean).join(' · '))), words, media, who, row(['talk'], ['again'], ['heart'], ['send']))],
    yt: () => [media, h('p', { class: 'doc' }, options?.title?.trim() || 'Your title'), head([time, SEEN[options?.visible] || 'Public', options?.paid && 'Includes paid promotion', options?.kids && 'Made for kids', ai].filter(Boolean).join(' · ')), words, row(['thumb', 'Like'], ['share', 'Share'])],
    li: () => [head(`${time} · ${id === 'li' && options?.connections ? 'Connections only' : 'Anyone'}`), words, media, under, title && h('p', { class: 'doc' }, title), row(...[['thumb', 'Like'], ['talk', 'Comment'], !options?.noReposts && ['again', 'Repost'], ['send', 'Send']].filter(Boolean))],
  }[id === 'lp' ? 'li' : id]();
  return h('article', { class: 'pv pv-' + (id === 'lp' ? 'li' : id), 'data-p': id, 'aria-label': `${a.name} preview${part}` }, body, reply);
}
const tabs = (ids, now, pick, bad = () => false) => ids.length > 1 && h('div', { class: 'tabs', role: 'group', 'aria-label': 'Preview for' }, ids.map(id =>
  h('button', { type: 'button', 'data-p': id, 'data-tab': id, 'aria-pressed': String(id === now), 'aria-label': ACC[id].name + (bad(id) ? ', needs a fix' : ''), onclick: () => pick(id) }, h('span', { class: 'badge' }, sign(id)), id === now && ACC[id].name, bad(id) && h('b', {}, '!'))));
// A preview that is only for looking at, for posts that can no longer be changed.
function shown(p) {
  const box = h('div', { class: 'shown' });
  const view = id => { const s = sent(p, id) && p.targets[id].sent; return s ? postView(id, s.text, s.media, s.at, s.alt, s.comment, s.options, s.more) : postView(id, face(id, p)[0], p.media, p.date, p.alt, face(id, p)[1], p.options, p.more); };
  const draw = id => { box.replaceChildren(...[tabs(p.acc, id, x => { draw(x); box.querySelector(`[data-tab=${x}]`).focus(); }), view(id)].filter(Boolean)); };
  draw(p.acc[0]);
  return box;
}
