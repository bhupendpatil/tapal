'use strict';
// What each platform accepts, checked while writing. limits.go has the last word.

const textOf = (id, v = w) => v.per[id] ?? v.text;
// Counts text the way each platform does. limits.go does the same and has the last word.
const LINK = /(?:https?:\/\/|\bwww\.)\S*[^\s.,!?;:)'"]|\b(?:[a-z0-9-]+\.)+(?:com|org|net|in|io|co|ai|me|shop|app|dev|info|biz|uk|us|eu|xyz|online|store|site|tech|blog|link|tv|gg|ly|be|de|fr|es|nl|ca|au)\b(?:\/\S*[^\s.,!?;:)'"])?/gi;
const E = '[\\u{1F000}-\\u{1FAFF}\\u2300-\\u23FF\\u2600-\\u27BF\\u2B00-\\u2BFF](?:\\uFE0F|[\\u{1F3FB}-\\u{1F3FF}])?';
const EMOJI = new RegExp(`[\\u{1F1E6}-\\u{1F1FF}]{2}|[0-9#*]\\uFE0F?\\u20E3|${E}[\\u{E0020}-\\u{E007F}]*(?:\\u200D${E})*|[\\xA9\\xAE\\u203C-\\u3299]\\uFE0F`, 'gu');
const links = t => t.match(LINK) || [], hasLink = t => links(t).length > 0;
function size(id, t) {
  if (id === 'li' || id === 'lp') return t.length;
  let n = 0;
  if (id === 'x') {
    t = t.replace(LINK, () => { n += 23; return ''; }).replace(EMOJI, () => { n += 2; return ''; });
    for (const c of t) { const u = c.codePointAt(0); n += u <= 0x10FF || u >= 0x2000 && u <= 0x200D || u >= 0x2010 && u <= 0x201F || u >= 0x2032 && u <= 0x2037 ? 1 : 2; }
    return n;
  }
  if (id === 'th') t = t.replace(EMOJI, e => { n += new TextEncoder().encode(e).length; return ''; });
  return n + [...t].length;
}
// What X charges, in millionths of a dollar. price.go works out the same, and testdata/prices.json holds both to it.
const MAYBE_LINK = /[\p{L}\p{M}\p{N}]\.[\p{L}\p{M}]{2,}/u; // X does not say what counts as a link
const xPrice = t => hasLink(t) || MAYBE_LINK.test(t) ? 200000 : 15000;
const xCost = (text, reply, files, altTexts) => xPrice(text) + 15000 * files + (reply.trim() ? xPrice(reply) : 0) + 5000 * altTexts;
const usd = n => '$' + (n / 1e6).toFixed(3).replace(/0$/, '');
const FILES = { fb: 10, ig: 20, th: 20, x: 20, li: 20, lp: 20, yt: 1 };
/* Link previews, polls and people on Instagram. extras.go says the same. */
const takesLink = id => id === 'fb' || linked(id);
const POLL = { th: 25, li: 30, lp: 30 }; // where Tapal can make polls, and how long a choice can be: Threads counts bytes
const IG_NAME = /^[A-Za-z0-9._]{1,30}$/;
const hostOf = link => { try { return /^https?:\/\/[^\s/?#@]+\.[^\s/?#@]+/i.test(link) && !/\s|%(?![\da-f]{2})/i.test(link) ? new URL(link).hostname.replace(/^www\./, '') : ''; } catch { return ''; } }; // empty for anything but a whole web address
const whole = link => link && !/^[a-z]+:/i.test(link) ? 'https://' + link : link;
const linkIn = text => whole(links(text.replace(/[^\s/]+@\S+/g, ' '))[0] || ''); // the first one, but not the end of an email address
const goTo = el => () => { if ($('c-extra').contains($(el))) $('c-extra').open = true; $(el).focus(); };
function extraIssue(id, v, text, strict) {
  const o = v.options || {}, name = linked(id) ? 'LinkedIn' : ACC[id].name, { poll, collaborators = [], people = [] } = o;
  if (o.link && takesLink(id)) {
    if (v.media.length) return [`${name} shows either files or a link preview. Remove one of them.`, 'Remove the link preview', dropLink];
    if (linked(id) && poll) return ['LinkedIn shows either a poll or a link preview. Remove one of them.', 'Remove the link preview', dropLink];
    if (strict && !hostOf(o.link)) return ['The link needs a whole web address, such as https://example.com.', 'Change it', goTo('c-link')];
    if (linked(id) && !o.title?.trim()) return ['LinkedIn needs a title for the link.', 'Write one', goTo('c-title')];
    if (linked(id) && [...o.title.trim()].length > 399) return ['The title of a LinkedIn link can have at most 399 characters.', 'Shorten it', goTo('c-title')];
  }
  if (poll) {
    const most = POLL[id], list = poll.choices.map(c => c.trim()), long = list.findIndex(c => (id === 'th' ? new TextEncoder().encode(c) : [...c]).length > most), twice = list.findIndex((c, i) => c && list.findIndex(d => d.toLowerCase() === c.toLowerCase()) < i);
    if (!most) return [`Tapal can make polls only on Threads and LinkedIn. Leave out ${name}, or give it its own version.`, ...(v.acc.length > 1 ? [`Leave out ${name}`, () => toggle(id)] : ['Remove the poll', dropPoll])];
    if (v.media.length) return [`${name} takes a poll only without files. Remove one of them.`, 'Remove the poll', dropPoll];
    if (list.length < 2) return ['A poll needs 2 to 4 choices.', 'Add one', addChoice];
    if (list.length > 4) return ['A poll needs 2 to 4 choices.', 'Keep the first 4', () => { poll.choices.length = 4; changed(); }];
    if (long >= 0) return [`A choice of the poll can have at most ${most} characters on ${name}.`, 'Shorten it', goTo('c-choice-' + long)];
    if (twice >= 0) return ['Two choices of the poll are the same.', 'Change it', goTo('c-choice-' + twice)];
    if (linked(id) && [...(poll.question || '').trim()].length > 140) return ['The question of a LinkedIn poll can have at most 140 characters.', 'Shorten it', goTo('c-question')];
    if (linked(id) && !DAYS[poll.days]) return ['Choose how long the LinkedIn poll runs.', 'Choose', goTo('c-days')];
    if (strict && id === 'th' && !text.trim()) return ['Write the question of the poll as the text of the post.', 'Write it', goTo('c-text')];
    if (strict && linked(id) && !poll.question?.trim()) return ['LinkedIn needs a question for the poll.', 'Write one', goTo('c-question')];
    if (strict && list.includes('')) return ['A choice of the poll is empty.', 'Fill it in', goTo('c-choice-' + list.indexOf(''))];
  }
  if (id !== 'ig') return;
  const odd = [...collaborators, ...people].find(n => !IG_NAME.test(n)), keep = (k, n) => () => { w.options[k] = w.options[k].slice(0, n); changed(); };
  if (collaborators.length > 3) return ['Instagram takes at most 3 collaborators.', 'Keep the first 3', keep('collaborators', 3)];
  if (collaborators.length && o.kind === 'story') return ['An Instagram Story cannot have collaborators. Remove them, or make it a normal post.', 'Remove them', keep('collaborators', 0)];
  if (people.length > 20) return ['Instagram takes at most 20 tagged people.', 'Keep the first 20', keep('people', 20)];
  if (odd) return [`"${odd}" is not an Instagram name. Use the name after the @.`, 'Change it', goTo(collaborators.includes(odd) ? 'c-collaborators' : 'c-people')];
}
function issue(id, v = w, strict = tried) {
  const kind = kindOf(id, v.options), title = v.options?.title?.trim() || '', t = kind === 'Story' ? '' : textOf(id, v), over = size(id, t) - ACC[id].limit, pdf = v.media.some(m => m.kind === 'pdf');
  const long = (id === 'x' || id === 'th') && size(id, v.comment || '') - ACC[id].limit;
  if (over > 0 && chains(id) && v.acc.length === 1) return [`${over} characters too long for ${ACC[id].name}.`, 'Split it into parts', () => split(id, -1)];
  if (over > 0) return [`${over} characters too long for ${ACC[id].name}.`, v.acc.length > 1 && `Make a separate version for ${ACC[id].name}`, () => separate(id)];
  if (long > 0) return [`The first reply is ${long} characters too long for ${ACC[id].name}.`, 'Shorten it', () => { commenting = true; draw(); $('c-comment').focus(); }];
  if (id === 'th' && new Set(links(v.comment || '')).size > 5) return ['Threads takes at most 5 links in the first reply.', 'Change it', () => { commenting = true; draw(); $('c-comment').focus(); }];
  if (id === 'x' && !ACC.x.hand && [t, v.comment || ''].some(s => new Set(s.match(/\$[A-Za-z]{1,6}\b/g)).size > 1)) return ['X lets apps send at most one cashtag, such as $ABC, in a post or reply.', 'Change it', () => $('c-text').focus()];
  if (id === 'yt' && v.media.length && (v.media.length > 1 || v.media[0].kind !== 'video')) return v.acc.length > 1 ? ['YouTube needs one video, and nothing else.', 'Leave out YouTube', () => toggle(id)] : ['YouTube needs one video, and nothing else.'];
  if (id === 'yt' && !v.media.length && (t || title || strict)) return ['YouTube needs a video.', 'Add one', () => $('c-add').click()];
  if (id === 'yt' && !title && (v.media.length || strict)) return ['YouTube needs a title.', 'Write one', () => $('c-title').focus()];
  if (id === 'yt' && [...title].length > 100) return [`The YouTube title is ${[...title].length - 100} characters too long.`, 'Shorten it', () => $('c-title').focus()];
  if (id === 'yt' && /[<>]/.test(title + t)) return ['YouTube does not take < or > in the title or the text.', 'Change it', () => $(/[<>]/.test(title) ? 'c-title' : 'c-text').focus()];
  const extra = extraIssue(id, v, t, strict);
  if (extra) return extra;
  if (kind && (v.media.length !== 1 || kind === 'Reel' && v.media[0].kind !== 'video' || pdf)) return [kind === 'Reel' ? 'A Reel needs one video, and nothing else.' : 'A Story needs one photo or one video.', 'Make it a normal post', () => { delete w.options.kind; changed(); }];
  if (pdf && !linked(id)) return v.acc.length > 1 ? ['PDFs only work on LinkedIn.', `Leave out ${ACC[id].name}`, () => toggle(id)] : ['PDFs only work on LinkedIn.', 'Remove the PDF', () => { w.media = w.media.filter(m => m.kind !== 'pdf'); changed(); }];
  if (pdf && !v.options?.title?.trim()) return ['LinkedIn needs a title for the PDF.', 'Write one', () => $('c-title').focus()];
  if (swipes(id, v.options, v.media) && !v.options.title?.trim()) return ['LinkedIn needs a title for the carousel.', 'Write one', () => $('c-title').focus()];
  if (pdf && v.media.length > 1) return ['LinkedIn takes a PDF on its own.', 'Remove the PDF', () => { w.media = w.media.filter(m => m.kind !== 'pdf'); changed(); }];
  if (id === 'th' && v.options?.replies === 'verified' || id === 'x' && v.options?.replies === 'followers') return [`${ACC[id].name} cannot limit replies to ${id === 'x' ? 'your followers' : 'verified accounts'}. Choose someone else who can reply${v.acc.length > 1 ? `, or make a separate version for ${ACC[id].name}` : ''}.`, 'Choose again', () => { $('c-extra').open = true; $('c-replies').focus(); }];
  const has = f => v.media.some(f), name = linked(id) ? 'LinkedIn' : ACC[id].name, gif = m => /\.gif$/.test(m.url), video = m => m.kind === 'video';
  const no = has(gif) && !linked(id) && id !== 'x' ? `A GIF does not move on ${name}. Use a video or a picture.`
    : has(gif) && id === 'x' && v.media.length > 1 ? 'X takes a GIF on its own.'
    : has(video) && id !== 'ig' && id !== 'th' && v.media.length > 1 ? `${name} takes one video on its own.`
    : v.media.length > FILES[id] ? `${name} takes at most ${FILES[id]} files in one post.`
    : id === 'ig' && (t.match(/#[\p{L}\p{M}\p{N}_]+/gu) || []).length > 30 ? 'Instagram takes at most 30 hashtags.'
    : id === 'th' && new Set(links(t)).size > 5 ? 'Threads takes at most 5 links.'
    : id === 'th' && /[.&]/.test(v.options?.topic || '') ? 'A Threads topic cannot contain a full stop or &.' : '';
  if (no && v.acc.length > 1) return [no, `Leave out ${ACC[id].name}`, () => toggle(id)];
  if (no && v === w && v.media.length > FILES[id]) return [no, `Keep the first ${FILES[id]}`, () => { w.media = w.media.slice(0, FILES[id]); changed(); }];
  if (no) return [no];
  if (id === 'ig' && kind === 'Story' && (v.options.ai || v.options.paid)) return ['Tapal cannot put an AI or paid partnership label on an Instagram Story.', v.acc.length > 1 ? 'Make a separate version for Instagram' : 'Turn it off', () => v.acc.length > 1 ? separate(id) : unlabel()];
  if (id === 'ig' && !v.media.length && (t || strict)) return ['Instagram needs a photo or video.', 'Add one', () => $('c-add').click()];
  if (strict && !t.trim() && !v.media.length) return ['There is nothing to post yet.', 'Write something', () => $('c-text').focus()];
  if (id === 'x' && !chains(id) && v.more?.length && !v.acc.includes('th') && !(v === w && orig && sent(orig, 'th'))) return ['Tapal posts threads on X only by hand.', 'Remove the other parts', () => { w.more = []; changed(); }];
  if (!chains(id) || !v.more) return;
  if (v.more.length > 24) return ['A chain can have at most 25 parts.', 'Remove the last one', () => removePart(w.more.length - 1)];
  for (const [i, p] of v.more.entries()) {
    const n = i + 2, bad = issue(id, { acc: [id], per: {}, options: {}, text: p.text, media: p.media }, strict);
    if (!bad) continue;
    if (size(id, p.text) > ACC[id].limit) return [`Part ${n}: ${bad[0]}`, 'Split it', () => split(id, i)];
    if (!p.text.trim() && !p.media.length) return [`Part ${n} is empty.`, 'Remove it', () => removePart(i)];
    return [`Part ${n}: ${bad[0]}`, 'Go to it', () => $('part-' + i).focus()];
  }
}
const unlabel = () => { delete w.options.ai; delete w.options.paid; changed(); };
// Says where the same text went out or is planned within 30 days of this post. It only warns.
// Of a chain, the first part counts: platforms compare one post at a time, and a last part such as "Follow for more" may come back.
const REPEAT = 30 * 864e5;
const wordsOn = (id, text, o) => kindOf(id, o) === 'Story' ? '' : text.normalize('NFC').replace(/\s+/g, ' ').trim().toLowerCase();
function repeats(v = w) {
  const found = new Map();
  for (const id of v.acc) {
    const mine = wordsOn(id, textOf(id, v), v.options);
    let near;
    for (const p of mine ? posts : []) {
      const t = p.targets[id], out = t?.sent, date = out ? out.at : p.date, far = Math.abs(date - v.date);
      if (!t || p.id === v.id || p.status === 'draft' || !out && ['failed', 'missed'].includes(t.status) || far > REPEAT || far >= near?.far) continue;
      if (wordsOn(id, out ? out.text : textOf(id, p), out ? out.options : p.options) !== mine) continue;
      near = { far, says: [out || t.status === 'published' ? 'already went out on' : t.status === 'unknown' ? 'may already be on' : 'is already planned for', when(date)] };
    }
    if (near) found.set(near.says.join(), [...near.says, [...(found.get(near.says.join())?.[2] || []), ACC[id].name]]);
  }
  const list = [...found.values()];
  return list.map(([what, date, names]) => `The same text ${what} ${new Intl.ListFormat('en').format(names)} (${date}).`).join(' ')
    + (list.length ? ` ${list.some(l => l[2].includes('X')) ? 'X refuses' : 'Platforms can refuse or hide'} repeats, so change a few words.` : '');
}
// Cuts a text into parts that fit: between paragraphs if possible, then sentences, lines and words.
function pieces(id, text) {
  const out = [];
  for (text = text.trim(); size(id, text) > ACC[id].limit;) {
    const most = text.slice(0, fitting(id, text)), ends = by => [...most.matchAll(by)].map(m => m.index + m[0].length).at(-1) || 0;
    const cut = [/\n\s*\n/g, /[.!?…।]+\s+/g, /\n/g].map(ends).find(n => n > most.length / 3) || ends(/\s+/g) || most.length;
    out.push(text.slice(0, cut).trim());
    text = text.slice(cut).trim();
  }
  return [...out, text];
}
