// the window's half of muon. go methods live on window.go.main.App
const $ = (id) => document.getElementById(id);
const all = (sel) => document.querySelectorAll(sel);
const app = () => window.go?.main?.App; // missing when the page is opened in a browser

// build an element. text goes in as text, never as html
function el(tag, props = {}, ...children) {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...children);
  return node;
}

const clock = (seconds) => {
  const s = Math.floor(seconds);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
};

const albums = fakeLibrary();
const ROW = 28; // every row in the all-tracks list, so row i sits at i * ROW
const rows = albums.flatMap((a, ai) => [{ head: true, ai }, ...a.tracks.map((_, k) => ({ ai, k }))]);

const state = {
  screen: 'library', filter: 'All', open: null,
  album: 0, track: 0, playing: false, seconds: 0,
  shuffle: 0, repeat: 0, history: [],
  file: null, // a real file opened with ctrl+o: { name, length }
};

const track = () => albums[state.album].tracks[state.track];
const length = () => (state.file ? state.file.length : track().seconds);

// ---- screens ----

function go(screen) {
  state.screen = screen;
  $('library').hidden = screen !== 'library';
  $('autoplay').hidden = screen !== 'autoplay';
  $('playing').hidden = screen !== 'playing';
  $('side').hidden = $('bar').hidden = screen === 'playing';
  for (const tab of ['library', 'autoplay']) {
    $(`tab-${tab}`).toggleAttribute('aria-current', false);
    if (tab === screen) $(`tab-${tab}`).setAttribute('aria-current', 'page');
  }
  closeAlbum();
  renderRows(true); // the list may have been hidden while it scrolled
}

// ---- album grid ----

const matches = (a) => state.filter === 'All' || a.family === state.filter || `${a.score} soundtrack` === state.filter;

function renderChips() {
  const names = ['All', ...families, 'Game soundtrack', 'Movie soundtrack'];
  $('chips').replaceChildren(...names.map((name) => el('button', {
    className: 'mu-chip', textContent: name, ariaPressed: String(state.filter === name),
    onclick: () => { state.filter = name; renderChips(); renderGrid(); },
  })));
}

function renderGrid() {
  const shown = albums.map((a, ai) => ({ a, ai })).filter(({ a }) => matches(a));
  $('album-count').textContent = `${shown.length} albums in ~/Music`;
  $('grid').replaceChildren(...shown.map(({ a, ai }) => {
    const art = el('span', { className: 'mu-art' });
    art.style.background = a.art;
    return el('button', { className: 'mu-tile', onclick: () => openAlbum(ai) },
      art,
      el('span', { className: 'ellipsis', textContent: a.title }),
      el('small', { className: 'ellipsis', textContent: a.artist }));
  }));
}

// ---- album flyout ----

function openAlbum(ai) {
  state.open = ai;
  const a = albums[ai];
  $('fly-art').style.background = a.art;
  $('fly-title').textContent = a.title;
  $('fly-artist').textContent = `${a.artist}, ${a.year}`;
  $('fly-family').value = a.family;
  $('fly-score').value = a.score;
  renderFlyTracks();
  $('fly-tracks').scrollTop = 0;
  $('flyout').hidden = false;
}

function closeAlbum() {
  state.open = null;
  $('flyout').hidden = true;
}

function renderFlyTracks() {
  if (state.open === null) return;
  $('fly-tracks').replaceChildren(...albums[state.open].tracks.map((t, k) => el('button', {
    className: 'mu-row',
    ariaCurrent: String(!state.file && state.open === state.album && k === state.track),
    onclick: () => { playTrack(state.open, k); showInList(state.album); },
  },
  el('small', { textContent: k + 1 }),
  el('span', { className: 'ellipsis', textContent: t.name }),
  el('small', { textContent: clock(t.seconds) }))));
}

// ---- all tracks: only the rows on screen exist ----

let firstRow = -1;
const stopListGlide = dragScroll($('list'));

function renderRows(force) {
  const list = $('list');
  const start = Math.max(0, Math.floor(list.scrollTop / ROW) - 4);
  if (!force && start === firstRow) return;
  firstRow = start;
  const count = Math.ceil(list.clientHeight / ROW) + 8;
  $('rows').replaceChildren(...rows.slice(start, start + count).map((r, n) => {
    const a = albums[r.ai];
    const line = el('button', { className: 'mu-line' });
    line.style.top = `${(start + n) * ROW}px`;
    if (r.head) {
      line.classList.add('mu-line--album');
      line.append(el('span', { textContent: `${a.title}, ${a.artist}` }));
      line.onclick = () => openAlbum(r.ai);
      return line;
    }
    const t = a.tracks[r.k];
    if (!state.file && r.ai === state.album && r.k === state.track) line.setAttribute('aria-current', 'true');
    line.append(
      el('span', { textContent: `${r.k + 1}. ${t.name}` }),
      el('small', { className: 'stars', textContent: '★'.repeat(t.rating), ariaLabel: `${t.rating} of 5 stars` }),
      el('small', { className: 'plays', textContent: t.plays, title: 'Plays' }));
    line.onclick = () => playTrack(r.ai, r.k);
    return line;
  }));
}

// glide the list so an album's header is at the top
function showInList(ai) {
  stopListGlide();
  const top = rows.findIndex((r) => r.head && r.ai === ai) * ROW;
  $('list').scrollTo({ top, behavior: stillPlease() ? 'auto' : 'smooth' });
}

// ---- pretend playback (real for a ctrl+o file) ----

function playTrack(album, k, remember = true) {
  if (remember) state.history = [...state.history, { album: state.album, track: state.track }].slice(-50);
  if (state.file && state.playing) app().Toggle(); // hush the real file
  Object.assign(state, { album, track: k, playing: true, seconds: 0, file: null });
  changed();
}

// where "next" goes. both shuffles step by a stride that shares no factor with the
// list length, so nothing repeats until everything has played
function following() {
  const n = albums[state.album].tracks.length;
  if (state.shuffle === 2) {
    const flat = rows.filter((r) => !r.head);
    const at = flat.findIndex((r) => r.ai === state.album && r.k === state.track);
    const to = flat[(at + 977) % flat.length];
    return { album: to.ai, track: to.k };
  }
  let step = 1;
  if (state.shuffle === 1) {
    const gcd = (a, b) => (b ? gcd(b, a % b) : a);
    step = [3, 5, 7].find((x) => gcd(x, n) === 1) || 1;
  }
  return { album: state.album, track: (state.track + step) % n };
}

function skip() {
  const to = following();
  playTrack(to.album, to.track);
  if (state.shuffle === 2) showInList(to.album);
}

function back() {
  const n = albums[state.album].tracks.length;
  const to = state.history.pop() || { album: state.album, track: (state.track + n - 1) % n };
  const moved = to.album !== state.album;
  playTrack(to.album, to.track, false);
  if (moved) showInList(to.album);
}

// a track ran out on its own
function ended() {
  if (state.repeat === 2) state.seconds = 0;
  else if (!state.repeat && !state.shuffle && state.track === albums[state.album].tracks.length - 1) {
    state.playing = false;
    state.seconds = 0;
    renderPlayer();
  } else skip();
}

function toggle() {
  state.playing = !state.playing;
  if (state.file) app().Toggle();
  renderPlayer();
}

function seek(percent) {
  state.seconds = length() * percent / 100;
  if (state.file) app().Seek(Math.round(state.seconds * 1000));
  renderTime();
}

// ---- player bar and now playing ----

// fake waveform until tracks get scanned
function waveform(seed) {
  let d = '';
  let x = seed * 7919 + 17;
  for (let n = 0; n < 120; n++) {
    x = (x * 48271) % 2147483647;
    const swell = 0.45 + 0.55 * Math.abs(Math.sin(n / 13 + seed));
    const h = Math.max(1, ((x % 1000) / 1000 * 0.5 + 0.5) * swell * 19);
    d += `M${n * 4 + 2} ${(20 - h).toFixed(1)}V${(20 + h).toFixed(1)}`;
  }
  return d;
}

const svg = (body, size = 18, filled = true) =>
  `<svg width="${size}" height="${size}" viewBox="0 0 24 24" ${filled ? 'fill="currentColor"' : 'fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"'} aria-hidden="true"><path d="${body}"/></svg>`;
const ICONS = {
  prev: svg('M5 5h2v14H5zM20 5L9 12l11 7z'),
  next: svg('M17 5h2v14h-2zM4 5l11 7-11 7z'),
  play: svg('M7 4l13 8-13 8z'),
  pause: svg('M6 4h4v16H6zM14 4h4v16h-4z'),
  shuffle: svg('M3 7h3c5 0 7 10 12 10h3M3 17h3c5 0 7-10 12-10h3M18 4l3 3-3 3M18 14l3 3-3 3', 18, false),
  repeat: svg('M17 3l3 3-3 3M4 11V9a3 3 0 0 1 3-3h13M7 21l-3-3 3-3M20 13v2a3 3 0 0 1-3 3H4', 18, false),
};

function buildPlayer() {
  const button = (className, html, onclick) => el('button', { className, innerHTML: html, onclick });
  for (const box of all('[data-transport]')) {
    const play = button('icon play', ICONS.play, toggle);
    const prev = button('icon', ICONS.prev, back);
    const next = button('icon', ICONS.next, skip);
    prev.ariaLabel = 'Previous track';
    next.ariaLabel = 'Next track';
    box.append(prev, play, next);
  }
  for (const box of all('[data-modes]')) {
    box.append(
      button('icon mode shuffle', `${ICONS.shuffle}<b></b>`, () => { state.shuffle = (state.shuffle + 1) % 3; renderPlayer(); }),
      button('icon mode repeat', `${ICONS.repeat}<b></b>`, () => { state.repeat = (state.repeat + 1) % 3; renderPlayer(); }));
  }
  for (const box of all('[data-wave]')) {
    const paths = '<svg viewBox="0 0 480 40" preserveAspectRatio="none" aria-hidden="true"><path/></svg>';
    box.innerHTML = `${paths}${paths}<input type="range" min="0" max="100" step="0.1" aria-label="Seek">`;
    box.querySelector('input').oninput = (e) => seek(Number(e.target.value));
  }
}

const fill = (name, text) => all(`[data-now="${name}"]`).forEach((n) => { n.textContent = text; });

function renderPlayer() {
  const a = albums[state.album];
  const name = state.file ? state.file.name : track().name;
  const artist = state.file ? 'From your files' : a.artist;
  fill('name', name);
  fill('artist', artist);
  fill('line', state.file ? artist : `${a.artist}, ${a.title}`);
  const next = following();
  fill('next', state.file ? '' : `Next: ${albums[next.album].tracks[next.track].name}, with a 3 second crossfade`);
  all('[data-now="art"]').forEach((n) => { n.style.background = state.file ? 'var(--night-card)' : a.art; });

  for (const b of all('.icon.play')) {
    b.innerHTML = state.playing ? ICONS.pause : ICONS.play;
    b.ariaLabel = state.playing ? 'Pause' : 'Play';
  }
  for (const b of all('.icon.shuffle')) {
    b.toggleAttribute('data-on', state.shuffle > 0);
    b.ariaLabel = b.title = ['Shuffle off', 'Shuffling this album', 'Shuffling everything'][state.shuffle];
    b.querySelector('b').textContent = ['', 'alb', 'all'][state.shuffle];
  }
  for (const b of all('.icon.repeat')) {
    b.toggleAttribute('data-on', state.repeat > 0);
    b.ariaLabel = b.title = ['Repeat off', 'Repeat album', 'Repeat this track'][state.repeat];
    b.querySelector('b').textContent = state.repeat === 2 ? '1' : '';
  }
  const d = waveform(state.album * 31 + state.track);
  all('[data-wave] path').forEach((p) => p.setAttribute('d', d));
  renderTime();
}

function renderTime() {
  const percent = length() ? Math.min(100, state.seconds / length() * 100) : 0;
  fill('elapsed', clock(state.seconds));
  fill('length', clock(length()));
  for (const box of all('[data-wave]')) {
    box.style.setProperty('--at', `${percent}%`);
    box.querySelector('input').value = percent;
  }
}

// the track changed: redraw everything that marks it
function changed() {
  renderPlayer();
  renderFlyTracks();
  renderRows(true);
}

// ---- wiring ----

// ctrl+o still plays a real file through phazor
async function openFile() {
  const name = await app()?.Open();
  if (!name) return;
  state.file = { name, length: 0 };
  state.playing = true;
  changed();
}

let last = performance.now();
setInterval(async () => {
  const now = performance.now();
  const passed = (now - last) / 1000;
  last = now;
  if (state.file) {
    const s = await app().Status();
    if (!state.file) return;
    state.file.length = s.length / 1000;
    state.seconds = s.position / 1000;
    if (state.playing !== s.playing && s.length) {
      state.playing = s.playing;
      renderPlayer();
    }
    renderTime();
  } else if (state.playing) {
    state.seconds += passed;
    if (state.seconds >= length()) ended();
    else renderTime();
  }
}, 200);

all('[data-go]').forEach((b) => { b.onclick = () => go(b.dataset.go); });
$('win-min').onclick = () => window.runtime.WindowMinimise();
$('win-max').onclick = $('grip').ondblclick = () => window.runtime.WindowToggleMaximise();
$('win-close').onclick = () => window.runtime.Quit();
$('paste').onsubmit = (e) => e.preventDefault(); // finding albums comes next
$('volume').oninput = (e) => app()?.SetVolume(Number(e.target.value));

$('fly-family').append(...[...families, 'None'].map((f) => el('option', { textContent: f })));
$('fly-family').onchange = (e) => { albums[state.open].family = e.target.value; renderGrid(); };
$('fly-score').onchange = (e) => { albums[state.open].score = e.target.value; renderGrid(); };
$('fly-play').onclick = () => playTrack(state.open, 0);
$('fly-close').onclick = closeAlbum;

window.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') closeAlbum();
  if (e.ctrlKey && e.key.toLowerCase() === 'o') { e.preventDefault(); openFile(); }
});

dragScroll($('main'));
dragScroll($('fly-tracks'));
$('list').addEventListener('scroll', () => renderRows(), { passive: true });
new ResizeObserver(() => renderRows(true)).observe($('list'));

$('track-count').textContent = `${(rows.length - albums.length).toLocaleString('en-GB')} tracks`;
$('rows').style.cssText = `position:relative;height:${rows.length * ROW}px`;
buildPlayer();
renderChips();
renderGrid();
go('library');
renderPlayer();
window.addEventListener('load', () => app()?.SetVolume(Number($('volume').value)));
