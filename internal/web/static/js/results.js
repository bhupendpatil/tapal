'use strict';
// How posts did, as each platform tells it, and when it did. Nothing is added up or worked out from
// these numbers: each platform counts in its own way, and YouTube does not allow it.

const COUNTS = { views: ['view', 'views'], likes: ['like', 'likes'], comments: ['comment', 'comments'], shares: ['share', 'shares'], saves: ['save', 'saves'] };
const told = (s, least = 0) => Object.entries(COUNTS).filter(([k]) => s?.[k] >= least).map(([k, names]) => `${s[k].toLocaleString('en')} ${names[s[k] === 1 ? 0 : 1]}`);
function ago(t) {
  const min = Math.round((Date.now() - t) / 6e4), say = new Intl.RelativeTimeFormat('en');
  return min < 1 ? 'just now' : min < 60 ? say.format(-min, 'minute') : min < 36 * 60 ? say.format(-Math.round(min / 60), 'hour') : say.format(-Math.round(min / 1440), 'day');
}
// One line for a card. With several places, each has only its first number.
function didOf(list) {
  const all = list.flatMap(p => outOf(p).map(id => [id, told(p.targets[id].stats, 1), p.targets[id].statsAt])).filter(([, said]) => said.length);
  const said = all.length === 1 ? all[0][1] : all.map(([id, said]) => `${said[0]} on ${ACC[id].name}`);
  return all.length > 0 && h('span', { class: 'did' }, [...said, `Updated ${ago(Math.min(...all.map(a => a[2])))}`].join(' · '));
}
// The numbers of one post, place by place. Nothing in practice mode, and nothing for places that never tell.
function results(p) {
  const places = () => outOf(p).filter(id => p.targets[id].stats || live && (ACC[id].measured || ACC[id].measureError));
  if (!places().length) return;
  const list = h('ul', { class: 'rows' }), age = h('p', { class: 'quote' });
  const draw = () => {
    const times = [...new Set(places().map(id => p.targets[id].statsAt).filter(Boolean).map(ago))];
    list.replaceChildren(...places().map(id => {
      const { stats, statsAt } = p.targets[id];
      return h('li', { class: 'did-on' }, badge(id), h('span', {}, h('b', {}, ACC[id].name), h('span', {}, told(stats).join(' · ') || (statsAt ? 'No numbers for this post' : 'No numbers yet')),
        times.length > 1 && statsAt && h('small', {}, `Updated ${ago(statsAt)}`), live && ACC[id].measureError && h('small', {}, ACC[id].measureError)));
    }));
    age.textContent = times.length === 1 ? `Updated ${times[0]}` : '';
    age.hidden = !age.textContent;
  };
  let asking = false;
  const again = pill('Update now', async () => {
    if (asking) return;
    asking = true;
    again.textContent = 'Updating…';
    const last = q => Math.max(0, ...Object.values(q.targets).map(t => t.statsAt || 0)), before = last(p);
    try {
      apply((await api('POST', `/posts/${p.id}/stats`)).state);
      p = posts.find(q => q.id === p.id) || p;
      draw();
      toast(last(p) > before ? 'Updated.' : 'There are no new numbers.', '', null, 3);
    } catch (e) { tell(e); } finally { asking = false; again.textContent = 'Update now'; }
  });
  draw();
  return h('section', { class: 'did-box', 'aria-label': 'How it did' }, h('h3', {}, 'How it did'), list, age, live && again);
}
const howItDid = p => sheet('How it did', shown(p), results(p), cancel());
// The best posts of the last 30 days, for each place on its own: by its views, or else its likes.
function best() {
  const from = Date.now() - 30 * 864e5;
  const by = id => (a, b) => { const [s, t] = [a, b].map(p => p.targets[id].stats); return (t.views ?? -1) - (s.views ?? -1) || (t.likes ?? -1) - (s.likes ?? -1); };
  const places = Object.keys(ACC).map(id => [id, posts.filter(p => outOf(p).includes(id) && outAt(p, id) > from && told(p.targets[id].stats, 1).length).sort(by(id))]).filter(([, list]) => list.length > 1); // one post alone is not the best of anything
  if (!places.length) return;
  const row = (id, p) => h('li', {}, h('button', { type: 'button', onclick: () => p.status === 'published' && !badComments(p).length ? open(p) : howItDid(p) }, badge(id),
    h('span', {}, h('b', {}, p.targets[id].sent?.text || p.text || p.media[0]?.name || 'No text'), h('small', {}, [...told(p.targets[id].stats, 1).slice(0, 2), `Updated ${ago(p.targets[id].statsAt)}`].join(' · ')))));
  return h('section', { class: 'group best' }, h('h2', {}, 'Best of the last 30 days'), h('ul', { class: 'rows' }, places.flatMap(([id, list]) => list.slice(0, Math.max(1, 4 - places.length)).map(p => row(id, p)))));
}
