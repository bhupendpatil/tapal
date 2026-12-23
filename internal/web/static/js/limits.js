'use strict';
// What each platform accepts, checked while writing. limits.go has the last word.

const textOf = (id, v = w) => v.per[id] ?? v.text;
// Counts text the way each platform does. limits.go does the same and has the last word.
const LINK = /(?:https?:\/\/|\bwww\.)\S*[^\s.,!?;:)'"]|\b(?:[a-z0-9-]+\.)+(?:com|org|net|in|io|co|ai|me|shop|app|dev|info|biz|uk|us|eu)\b(?:\/\S*[^\s.,!?;:)'"])?/gi;
const E = '[\\u{1F000}-\\u{1FAFF}\\u2300-\\u23FF\\u2600-\\u27BF\\u2B00-\\u2BFF](?:\\uFE0F|[\\u{1F3FB}-\\u{1F3FF}])?';
const EMOJI = new RegExp(`[\\u{1F1E6}-\\u{1F1FF}]{2}|[0-9#*]\\uFE0F?\\u20E3|${E}[\\u{E0020}-\\u{E007F}]*(?:\\u200D${E})*|[\\u203C-\\u3299]\\uFE0F`, 'gu');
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
const FILES = { fb: 10, ig: 20, th: 20, x: 20, li: 20, lp: 20 };
function issue(id, v = w, strict = tried) {
  const kind = kindOf(id, v.options), t = kind === 'Story' ? '' : textOf(id, v), over = size(id, t) - ACC[id].limit, pdf = v.media.some(m => m.kind === 'pdf');
  const long = (id === 'x' || id === 'th') && size(id, v.comment || '') - ACC[id].limit;
  if (over > 0) return [`${over} characters too long for ${ACC[id].name}.`, v.acc.length > 1 && `Make a separate version for ${ACC[id].name}`, () => separate(id)];
  if (long > 0) return [`The first reply is ${long} characters too long for ${ACC[id].name}.`, 'Shorten it', () => { commenting = true; draw(); $('c-comment').focus(); }];
  if (kind && (v.media.length !== 1 || kind === 'Reel' && v.media[0].kind !== 'video' || pdf)) return [kind === 'Reel' ? 'A Reel needs one video, and nothing else.' : 'A Story needs one photo or one video.', 'Make it a normal post', () => { delete w.options.kind; changed(); }];
  if (pdf && !linked(id)) return ['PDFs only work on LinkedIn.', `Leave out ${ACC[id].name}`, () => toggle(id)];
  if (pdf && !v.options?.title?.trim()) return ['LinkedIn needs a title for the PDF.', 'Write one', () => $('c-title').focus()];
  if (swipes(id, v.options, v.media) && !v.options.title?.trim()) return ['LinkedIn needs a title for the carousel.', 'Write one', () => $('c-title').focus()];
  if (pdf && v.media.length > 1) return ['LinkedIn takes a PDF on its own.', 'Remove the PDF', () => { w.media = w.media.filter(m => m.kind !== 'pdf'); changed(); }];
  const has = f => v.media.some(f), name = linked(id) ? 'LinkedIn' : ACC[id].name, gif = m => /\.gif$/.test(m.url), video = m => m.kind === 'video';
  const no = has(gif) && !linked(id) && id !== 'x' ? `A GIF does not move on ${name}. Use a video or a picture.`
    : has(gif) && id === 'x' && v.media.length > 1 ? 'X takes a GIF on its own.'
    : has(video) && id !== 'ig' && id !== 'th' && v.media.length > 1 ? `${name} takes one video on its own.`
    : v.media.length > FILES[id] ? `${name} takes at most ${FILES[id]} files in one post.`
    : id === 'ig' && (t.match(/#[\p{L}\p{M}\p{N}_]+/gu) || []).length > 30 ? 'Instagram takes at most 30 hashtags.'
    : id === 'th' && new Set(links(t)).size > 5 ? 'Threads takes at most 5 links.'
    : id === 'th' && /[.&]/.test(v.options?.topic || '') ? 'A Threads topic cannot contain a full stop or &.' : '';
  if (no) return [no, `Leave out ${ACC[id].name}`, () => toggle(id)];
  if (id === 'ig' && kind === 'Story' && (v.options.ai || v.options.paid)) return ['Tapal cannot put an AI or paid partnership label on an Instagram Story.', 'Turn it off', () => { delete w.options.ai; delete w.options.paid; changed(); }];
  if (id === 'ig' && !v.media.length && (t || strict)) return ['Instagram needs a photo or video.', 'Add one', () => $('c-file').click()];
  if (strict && !t.trim() && !v.media.length) return ['There is nothing to post yet.', 'Write something', () => $('c-text').focus()];
}
