'use strict';
// Saved texts: hashtags, an address or a signature, ready to put into a post.

let field = null; // the box that was last written in
$('composer').addEventListener('focusin', e => { if (e.target.matches('textarea')) field = e.target; });
$('composer').addEventListener('close', () => { field = null; });
// Parts that are out are disabled, and boxes that do not apply are hidden.
const target = () => [field, $('c-text'), ...$('c-parts').querySelectorAll('textarea')].find(el => el?.isConnected && !el.disabled && !el.closest('[hidden]'));

function putSaved(text) {
  const el = target();
  if (!el) return toast('Everything here is already out. Add to the thread first.');
  const end = el === field ? el.selectionEnd : el.value.length, before = el.value.slice(0, end), after = el.value.slice(end);
  const gap = !after.trim() || text.includes('\n') ? '\n\n' : ' ';
  const words = (/(^|[\s(])$/.test(before) ? '' : gap) + text + (/^($|[\s.,!?;:)])/.test(after) ? '' : gap);
  if (el.maxLength >= 0 && el.value.length + words.length > el.maxLength) return toast(`This does not fit. There is room for ${el.maxLength} characters here.`);
  el.focus();
  el.setSelectionRange(end, end); // selected words are never replaced
  // Old, but the only way that the browser's own undo knows about. It counts as typing, so everything else follows.
  if (!document.execCommand('insertText', false, words)) { el.setRangeText(words, end, end, 'end'); el.dispatchEvent(new Event('input')); }
}
function savedSheet() {
  const writing = $('composer').open, el = writing && target();
  const chosen = el && el === field ? el.value.slice(el.selectionStart, el.selectionEnd).trim() : '';
  sheet('Saved texts',
    snippets.length ? h('ul', { class: 'rows' }, snippets.map(s => h('li', {},
      h('button', { type: 'button', 'aria-label': `${writing ? 'Add' : 'Change'} ${s.name}`, onclick: writing ? closing(() => putSaved(s.text)) : () => editSaved(s) }, h('span', {}, h('b', {}, s.name), h('small', {}, s.text))),
      writing && h('button', { type: 'button', class: 'round more', 'aria-label': `Change or delete ${s.name}`, onclick: () => editSaved(s) }, '⋯'))))
      : h('p', {}, 'Nothing is saved yet. Keep hashtags, an address or a signature here, and add them to any post with two taps.'),
    writing && !chosen && h('p', { class: 'quote' }, 'To save words from your post, close this and select them first.'),
    pill(chosen ? 'Save the selected text' : 'New saved text', () => editSaved({ name: '', text: chosen }), snippets.length ? '' : 'primary'),
    !writing && pill('Back to Settings', settings), cancel());
}
async function keepSaved(method, path, body) {
  if (busy) return;
  busy = true;
  try { apply((await api(method, path, body)).state); return true; } catch (e) { tell(e); } finally { busy = false; }
}
function editSaved({ id, name, text }) {
  const title = h('input', { value: name, maxlength: 60, required: true, placeholder: 'Coffee tags' }), box = h('textarea', { id: 't-text', maxlength: 3000, required: true, placeholder: '#coffee #latteart' });
  box.value = text;
  sheet(id ? 'Change this text' : 'New saved text', h('form', { onsubmit: async e => {
    e.preventDefault();
    if (await keepSaved('POST', '/snippets', { id, name: title.value, text: box.value })) { savedSheet(); toast('Text saved.'); }
  } }, h('label', { class: 'field' }, 'Name', title), h('label', { class: 'field' }, 'Text', box), h('button', { class: 'pill primary' }, 'Save')),
  id && pill('Delete', async () => {
    if (!await keepSaved('DELETE', '/snippets/' + id)) return;
    savedSheet();
    toast('Deleted.', 'Undo', async () => { if (await keepSaved('POST', '/snippets', { name, text }) && $('sheet').open && $('sheet-h').textContent === 'Saved texts') savedSheet(); });
  }), pill('Back', savedSheet));
  title.focus();
}
$('c-snippet').onclick = savedSheet;
