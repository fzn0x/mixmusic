// The page a phone controls MixMusic from (#560). It pairs once, by the QR
// code's secret or by a code the computer shows, then keeps the token the
// computer gives in this browser and sends it only in a header. The state
// comes over Server-Sent Events, read with fetch so that the header goes
// too. Every text is set as text, never as markup.
'use strict';

const $ = (id) => document.getElementById(id);
const TOKEN = 'mixmusic-token';
const NAME = 'mixmusic-phone-name';

let look = { computer: 'MixMusic', words: {}, colors: {} };
let token = localStorage.getItem(TOKEN) || '';
let secret = '';
let ask = '';
let state = null;
let stateAt = 0;
let seeking = false;
let stream = null;
let retry = 1000;
let coverEntry = null;
let coverURL = '';

const w = (key) => look.words[key] || '';

// Random IDs for commands, which the computer runs once each. The page is
// plain HTTP, where crypto.randomUUID isn't offered: getRandomValues is.
function rid() {
  const b = new Uint8Array(12);
  crypto.getRandomValues(b);
  return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
}

function time(ms) {
  const s = Math.max(0, Math.floor(ms / 1000));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const ss = String(s % 60).padStart(2, '0');
  return h > 0 ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`;
}

function setLink(on, label) {
  const d = $('link');
  d.classList.toggle('on', on);
  d.title = label;
  d.setAttribute('aria-label', label);
}

async function api(path, body) {
  const headers = { 'Content-Type': 'application/json' };
  if (token) headers.Authorization = 'Bearer ' + token;
  const res = await fetch(path, { method: 'POST', headers, body: JSON.stringify(body), cache: 'no-store' });
  if (res.status === 401) unpaired();
  return res;
}

async function readError(res) {
  try {
    const j = await res.json();
    return j.error || '';
  } catch {
    return '';
  }
}

// The look: the computer's name, language, colors and words.
async function loadLook() {
  try {
    const res = await fetch('/api/look', { cache: 'no-store' });
    if (res.ok) look = await res.json();
  } catch {
    // The defaults stay.
  }
  document.documentElement.lang = look.lang || 'en';
  document.documentElement.dir = look.dir || 'ltr';
  for (const [k, v] of Object.entries(look.colors || {})) {
    if (/^#[0-9a-fA-F]{3,8}$/.test(v)) document.documentElement.style.setProperty('--' + k, v);
  }
  $('computer').textContent = look.computer;
  document.title = w('title') || 'MixMusic';
  const labels = {
    previous: 'previous', next: 'next', shuffle: 'shuffle', mute: 'mute', seek: 'seek', volume: 'volume',
  };
  for (const [id, key] of Object.entries(labels)) $(id).setAttribute('aria-label', w(key));
  $('next-title').textContent = w('upNext');
  $('clear').textContent = w('clear');
  $('clear').setAttribute('aria-label', w('clearLabel'));
  $('search').placeholder = w('search');
  $('search').setAttribute('aria-label', w('search'));
  $('name-label').textContent = w('name');
  $('code-label').textContent = w('code');
}

// Pairing.

function showPair(note) {
  $('player').hidden = true;
  $('pair').hidden = false;
  stopStream();
  setLink(false, '');
  $('name').value = localStorage.getItem(NAME) || '';
  $('code-row').hidden = !ask;
  $('pair-intro').textContent = secret ? w('introQR') : ask ? w('typeCode') : w('introCode');
  $('pair-go').textContent = secret || ask ? w('pair') : w('getCode');
  $('pair-note').textContent = note || '';
  (ask ? $('code') : $('name')).focus();
}

const errors = {
  busy: 'busy', expired: 'expired', wrong: 'wrong', refused: 'refused', canceled: 'canceled', name: 'name',
};

async function pairGo() {
  const name = $('name').value.trim();
  if (!name) {
    $('pair-note').textContent = w('name');
    $('name').focus();
    return;
  }
  localStorage.setItem(NAME, name);
  const go = $('pair-go');
  go.disabled = true;
  try {
    if (!secret && !ask) {
      const res = await api('/api/code', { name });
      if (!res.ok) {
        showPair(w(errors[await readError(res)] || 'expired'));
        return;
      }
      ask = (await res.json()).ask;
      showPair('');
      return;
    }
    $('pair-note').textContent = secret ? w('waiting') : w('checking');
    const body = secret ? { name, secret } : { name, ask, code: $('code').value };
    secret = '';
    ask = '';
    const res = await api('/api/pair', body);
    if (!res.ok) {
      showPair(w(errors[await readError(res)] || 'expired'));
      return;
    }
    token = (await res.json()).token;
    localStorage.setItem(TOKEN, token);
    showPlayer();
  } catch {
    showPair(w('offline'));
  } finally {
    go.disabled = false;
  }
}

function unpaired() {
  token = '';
  localStorage.removeItem(TOKEN);
  showPair(w('unpaired'));
}

// The player.

function showPlayer() {
  $('pair').hidden = true;
  $('player').hidden = false;
  render();
  startStream();
}

function stopStream() {
  if (stream) stream.abort();
  stream = null;
}

async function startStream() {
  stopStream();
  const ctl = new AbortController();
  stream = ctl;
  setLink(false, w('connecting'));
  try {
    const res = await fetch('/api/events', { headers: { Authorization: 'Bearer ' + token }, signal: ctl.signal, cache: 'no-store' });
    if (res.status === 401) {
      unpaired();
      return;
    }
    if (!res.ok || !res.body) throw new Error('stream');
    const reader = res.body.getReader();
    const dec = new TextDecoder();
    let buf = '';
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += dec.decode(value, { stream: true });
      let i;
      while ((i = buf.indexOf('\n\n')) >= 0) {
        const chunk = buf.slice(0, i);
        buf = buf.slice(i + 2);
        let event = 'message';
        let data = '';
        for (const line of chunk.split('\n')) {
          if (line.startsWith('event:')) event = line.slice(6).trim();
          else if (line.startsWith('data:')) data += line.slice(5).trim();
        }
        if (event === 'state' && data) {
          state = JSON.parse(data);
          stateAt = performance.now();
          retry = 1000;
          setLink(true, look.computer);
          render();
        }
      }
    }
  } catch {
    if (ctl.signal.aborted) return;
  }
  if (stream !== ctl || !token) return;
  setLink(false, w('offline'));
  setTimeout(() => {
    if (stream === ctl && token) startStream();
  }, retry);
  retry = Math.min(retry * 2, 8000);
}

function position() {
  if (!state) return 0;
  let p = state.positionMs || 0;
  if (state.playing && !state.live) p += performance.now() - stateAt;
  return state.durationMs ? Math.min(p, state.durationMs) : p;
}

function send(op, extra) {
  api('/api/command', Object.assign({ id: rid(), op }, extra || {})).catch(() => {});
}

function icon(paths) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  for (const d of paths) {
    const p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    p.setAttribute('d', d);
    svg.appendChild(p);
  }
  return svg;
}

function button(label, paths, fn) {
  const b = document.createElement('button');
  b.type = 'button';
  b.setAttribute('aria-label', label);
  b.title = label;
  b.appendChild(icon(paths));
  b.addEventListener('click', fn);
  return b;
}

function line(title, sub, fn) {
  const b = document.createElement('button');
  b.type = 'button';
  b.className = 'line';
  const t = document.createElement('span');
  t.textContent = title;
  b.appendChild(t);
  if (sub) {
    const s = document.createElement('span');
    s.textContent = sub;
    b.appendChild(s);
  }
  b.addEventListener('click', fn);
  return b;
}

const ICONS = {
  up: ['M12 19V5M6 11l6-6 6 6'],
  down: ['M12 5v14M6 13l6 6 6-6'],
  remove: ['M6 6l12 12M18 6 6 18'],
  next: ['M4 6h11M4 12h11M4 18h7M17 14l4 4-4 4'],
  last: ['M12 5v14M5 12h14'],
};

function renderCover(entry) {
  if (entry === coverEntry) return;
  coverEntry = entry;
  const img = $('cover');
  img.hidden = true;
  if (coverURL) URL.revokeObjectURL(coverURL);
  coverURL = '';
  if (entry === null) return;
  fetch('/api/cover?entry=' + encodeURIComponent(entry), { headers: { Authorization: 'Bearer ' + token } })
    .then((res) => (res.ok ? res.blob() : null))
    .then((blob) => {
      if (!blob || coverEntry !== entry) return;
      coverURL = URL.createObjectURL(blob);
      img.src = coverURL;
      img.hidden = false;
    })
    .catch(() => {});
}

function render() {
  const s = state || {};
  const t = s.track;
  $('title').textContent = t ? t.title : w('nothing');
  $('artists').textContent = t && t.artists ? t.artists.join(', ') : '';
  $('album').textContent = t && t.album ? t.album : '';
  renderCover(t ? t.entry || '' : null);
  const playing = !!s.playing;
  $('toggle').setAttribute('aria-label', playing ? w('pause') : w('play'));
  $('toggle-icon').setAttribute('d', playing ? 'M7 5h4v14H7zM13 5h4v14h-4z' : 'M8 5v14l11-7z');
  for (const id of ['toggle', 'previous', 'next', 'seek']) $(id).disabled = !t;
  $('seek').disabled = !t || !!s.live || !s.durationMs;
  $('seek').max = String(s.durationMs || 0);
  $('length').textContent = s.live ? '' : time(s.durationMs || 0);
  tick();
  $('shuffle').setAttribute('aria-pressed', String(!!s.shuffle));
  const repeat = s.repeat || '';
  $('repeat').setAttribute('aria-pressed', String(repeat !== ''));
  $('repeat').setAttribute('aria-label', w(repeat === 'one' ? 'repeatOne' : repeat === 'all' ? 'repeatAll' : 'repeatOff'));
  $('repeat-one').textContent = repeat === 'one' ? '1' : '';
  const volume = Math.round((s.volume || 0) * 100);
  if (document.activeElement !== $('volume')) $('volume').value = String(volume);
  $('volume-at').textContent = (s.muted ? 0 : volume) + '%';
  $('mute').setAttribute('aria-label', s.muted ? w('unmute') : w('mute'));
  $('mute-waves').style.display = s.muted ? 'none' : '';
  renderQueue(s.next || []);
}

function renderQueue(next) {
  const ol = $('queue');
  ol.replaceChildren();
  $('clear').disabled = next.length === 0;
  next.forEach((t, i) => {
    const li = document.createElement('li');
    li.appendChild(line(t.title, (t.artists || []).join(', '), () => send('playEntry', { entry: t.entry })));
    if (i > 0) li.appendChild(button(w('moveUp'), ICONS.up, () => send('move', { entry: t.entry, to: next[i - 1].entry })));
    if (i < next.length - 1) li.appendChild(button(w('moveDown'), ICONS.down, () => send('move', { entry: t.entry, to: next[i + 1].entry })));
    li.appendChild(button(w('remove'), ICONS.remove, () => send('remove', { entry: t.entry })));
    ol.appendChild(li);
  });
}

function tick() {
  if (!state || seeking) return;
  const p = position();
  $('at').textContent = state.live ? '' : time(p);
  $('seek').value = String(p);
}

// Search.

const KINDS = [['song', 'songs'], ['video', 'videos'], ['album', 'albums'], ['artist', 'artists'], ['playlist', 'playlists']];

async function search(query) {
  const note = $('search-note');
  const box = $('results');
  box.replaceChildren();
  note.textContent = w('searching');
  let found;
  try {
    const res = await api('/api/search', { query });
    if (!res.ok) throw new Error('search');
    found = await res.json();
  } catch {
    note.textContent = w('searchFailed');
    return;
  }
  const results = found.results || [];
  note.textContent = results.length ? '' : w('noResults');
  for (const [kind, title] of KINDS) {
    const of = results.filter((r) => r.kind === kind);
    if (!of.length) continue;
    const h = document.createElement('h3');
    h.textContent = w(title);
    box.appendChild(h);
    const ol = document.createElement('ol');
    for (const r of of) {
      const li = document.createElement('li');
      const sub = (r.artists || []).join(', ') || r.owner || r.year || '';
      li.appendChild(line(r.title, sub, () => play(r.id, 'now')));
      li.appendChild(button(w('playNext'), ICONS.next, () => play(r.id, 'next')));
      li.appendChild(button(w('addToQueue'), ICONS.last, () => play(r.id, 'last')));
      ol.appendChild(li);
    }
    box.appendChild(ol);
  }
}

function play(id, when) {
  api('/api/play', { id, when }).catch(() => {});
}

// Wiring.

function wire() {
  $('pair-go').addEventListener('click', pairGo);
  for (const id of ['name', 'code']) {
    $(id).addEventListener('keydown', (e) => {
      if (e.key === 'Enter') pairGo();
    });
  }
  $('toggle').addEventListener('click', () => {
    if (!state) return;
    state.playing = !state.playing;
    state.positionMs = position();
    stateAt = performance.now();
    send(state.playing ? 'play' : 'pause');
    render();
  });
  $('previous').addEventListener('click', () => send('previous'));
  $('next').addEventListener('click', () => send('next'));
  $('shuffle').addEventListener('click', () => send('shuffle', { shuffle: !(state && state.shuffle) }));
  $('repeat').addEventListener('click', () => {
    const r = (state && state.repeat) || '';
    send('repeat', { repeat: r === '' ? 'all' : r === 'all' ? 'one' : '' });
  });
  $('mute').addEventListener('click', () => send('mute', { muted: !(state && state.muted) }));
  const seek = $('seek');
  seek.addEventListener('input', () => {
    seeking = true;
    $('at').textContent = time(Number(seek.value));
  });
  seek.addEventListener('change', () => {
    seeking = false;
    const at = Number(seek.value);
    if (state) {
      state.positionMs = at;
      stateAt = performance.now();
    }
    send('seek', { positionMs: at });
  });
  let volumeAt = 0;
  const volume = $('volume');
  const setVolume = (final) => {
    const now = performance.now();
    if (!final && now - volumeAt < 150) return;
    volumeAt = now;
    $('volume-at').textContent = volume.value + '%';
    send('volume', { volume: Number(volume.value) / 100 });
  };
  volume.addEventListener('input', () => setVolume(false));
  volume.addEventListener('change', () => setVolume(true));
  $('clear').addEventListener('click', () => send('clear'));
  $('search-form').addEventListener('submit', (e) => {
    e.preventDefault();
    const q = $('search').value.trim();
    if (q) search(q);
    $('search').blur();
  });
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible' && token && !$('player').hidden) startStream();
  });
  setInterval(tick, 250);
}

async function start() {
  // The QR code's secret comes after the #, which the browser never sends:
  // it leaves the address at once, so that a bookmark doesn't keep it.
  secret = location.hash.slice(1);
  if (secret) history.replaceState(null, '', location.pathname);
  await loadLook();
  wire();
  if (token) showPlayer();
  else showPair('');
}

start();
