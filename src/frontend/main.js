// the window's half of muon. go methods live on window.go.main.App
const $ = (id) => document.getElementById(id)
const all = (sel) => document.querySelectorAll(sel)
const app = () => window.go?.main?.App // missing when the page is opened in a browser

// build an element. text goes in as text, never as html
function el(tag, props = {}, ...children) {
  const node = Object.assign(document.createElement(tag), props)
  node.append(...children)
  return node
}

const clock = (seconds) => {
  const s = Math.floor(seconds)
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}

let albums = []
let rows = [] // one per line of the all-tracks list: album headers and tracks
let folder = ''
let scanning = true
const ROW = 28 // every row in the all-tracks list, so row i sits at i * ROW

const state = {
  screen: 'library',
  filter: 'All',
  menu: null,
  album: 0,
  track: 0,
  playing: false,
  seconds: 0,
  shuffle: 0,
  repeat: 0,
  history: [],
  queue: [],
  from: null,
  loaded: false, // phazor has the current track
  armed: false, // it has been seen playing, so reaching the end means something
  tail: false, // you scrubbed into the last 3 seconds, so let it play out
  fadeNext: localStorage.getItem('fadeNext') === 'on', // crossfade when a track runs out
  auto: false, // the change under way is muon's, not a click
  serial: 0, // goes up with every new track, so late answers can be ignored
  file: null, // a file opened with ctrl+o: { name, length }
  notice: '',
}

// undefined while the library is empty
const track = () => albums[state.album]?.tracks[state.track]
const length = () => (state.file ? state.file.length : track()?.seconds || 0)

// a cover: the picture from go, over a plain square for albums without one
function paint(node, a) {
  const key = a ? `${a.id} ${a.art}` : ''
  if (node.dataset.album === key) return
  node.dataset.album = key
  if (!a) return node.replaceChildren()
  const img = el('img', {
    src: `/cover/${a.id}?v=${encodeURIComponent(a.art || '')}`,
    alt: '',
    loading: 'lazy',
    draggable: false,
  })
  img.onerror = () => img.remove()
  node.replaceChildren(img)
}

// ---- screens ----

// where each scroller was, because hiding a screen forgets it
const kept = { main: 0, list: 0 }

function showScreen(screen) {
  // not "go": that name belongs to the wails bindings, window.go
  if (state.screen === 'library') kept.main = $('main').scrollTop
  kept.list = $('list').scrollTop
  state.screen = screen
  $('library').hidden = screen !== 'library'
  $('discover').hidden = screen !== 'discover'
  $('artists').hidden = screen !== 'artists'
  $('add').hidden = screen !== 'add'
  $('settings').hidden = screen !== 'settings'
  if (screen === 'discover') suggest()
  if (screen === 'settings') loadSettings()
  for (const tab of ['library', 'discover', 'artists', 'add', 'settings']) {
    $(`tab-${tab}`).toggleAttribute('aria-current', false)
    if (tab === screen) $(`tab-${tab}`).setAttribute('aria-current', 'page')
  }
  closeMenu()
  $('main').scrollTop = screen === 'library' ? kept.main : 0
  $('list').scrollTop = kept.list
  renderRows(true) // the list may have been hidden while it scrolled
}

// ---- order: the grid and the all-tracks list always share it ----

const SORTS = { album: 'Album', artist: 'Artist', genre: 'Genre' }
let sortBy = SORTS[localStorage.getItem('sort')]
  ? localStorage.getItem('sort')
  : 'album'

// soundtracks with no genre get their own groups instead of one big "no genre" pile
const groupOf = (a) =>
  a.family !== 'None'
    ? a.family
    : a.score !== 'No'
      ? `${a.score} soundtrack`
      : 'No genre'
const GROUPS = [...families, 'Game soundtrack', 'Movie soundtrack', 'No genre']

const compare = new Intl.Collator(undefined, {
  numeric: true,
  sensitivity: 'base',
}).compare
const byAlbum = (a, b) =>
  compare(a.title, b.title) || compare(a.artist, b.artist)
const ORDERS = {
  album: byAlbum,
  artist: (a, b) =>
    compare(a.artist, b.artist) || a.year - b.year || byAlbum(a, b),
  genre: (a, b) =>
    GROUPS.indexOf(groupOf(a)) - GROUPS.indexOf(groupOf(b)) || byAlbum(a, b),
}

// put albums in order. indexes move, so the playing and open ones are found again by id.
// returns whether the playing track is still there
function arrange(list) {
  const playing = track()?.id
  albums = list.sort(ORDERS[sortBy])
  rows = albums.flatMap((a, ai) => [
    { head: true, ai },
    ...a.tracks.map((_, k) => ({ ai, k })),
  ])
  const now = find(playing)
  Object.assign(state, now || { album: 0, track: 0 })
  return Boolean(now)
}

function renderSorts() {
  $('sorts').replaceChildren(
    el('span', { className: 'soft small', textContent: 'Sort' }),
    ...Object.entries(SORTS).map(([key, label]) =>
      el('button', {
        className: 'mu-chip',
        textContent: label,
        ariaPressed: String(sortBy === key),
        onclick: () => {
          sortBy = key
          localStorage.setItem('sort', key)
          arrange(albums)
          cursor = 0
          renderSorts()
          renderGrid()
          renderRows(true)
          $('list').scrollTop = 0
        },
      })
    )
  )
}

// ---- album grid ----

const FILTERS = [
  'All',
  ...families,
  'Game soundtrack',
  'Movie soundtrack',
  'Not a soundtrack',
  'No genre',
]

function matches(a) {
  if (state.filter === 'All') return true
  if (state.filter === 'Not a soundtrack') return a.score === 'No'
  if (state.filter === 'No genre') return a.family === 'None'
  return a.family === state.filter || `${a.score} soundtrack` === state.filter
}

function renderChips() {
  $('chips').replaceChildren(
    ...FILTERS.map((name) =>
      el('button', {
        className: 'mu-chip',
        textContent: name,
        ariaPressed: String(state.filter === name),
        onclick: () => {
          state.filter = name
          localStorage.setItem('filter', name)
          picked.clear()
          renderChips()
          renderGrid()
        },
      })
    )
  )
}

let cursor = 0 // which shown album the arrow keys are on

const picked = new Set() // ids of selected albums, so they survive re-sorting
let anchor = null // where a shift selection starts

const albumOf = (tile) => albums[Number(tile.id.slice(5))]

function markPicked() {
  for (const t of gridTiles())
    t.classList.toggle('picked', picked.has(albumOf(t).id))
  renderRows(true) // album headers in the list show the selection too
  $('picked-bar').hidden = !picked.size
  $('picked-count').textContent = `${picked.size} selected`
}

function clearPicked() {
  picked.clear()
  markPicked()
}

// shift takes everything from the anchor to here, ctrl adds or removes one
function select(i, e) {
  const tiles = gridTiles()
  const id = albumOf(tiles[i]).id
  if (e.shiftKey) {
    const from = Math.max(
      0,
      tiles.findIndex((t) => albumOf(t).id === anchor)
    )
    if (!e.ctrlKey && !e.metaKey) picked.clear()
    for (const t of tiles.slice(Math.min(from, i), Math.max(from, i) + 1))
      picked.add(albumOf(t).id)
  } else {
    if (!picked.delete(id)) picked.add(id)
    anchor = id
  }
  markPicked()
}

const gridTiles = () => [...$('grid').querySelectorAll('.mu-tile')]

function moveCursor(to) {
  const tiles = gridTiles()
  if (!tiles.length) return
  cursor = Math.max(0, Math.min(tiles.length - 1, to))
  tiles.forEach((t, i) => {
    t.classList.toggle('cursor', i === cursor)
    t.ariaSelected = String(i === cursor)
  })
  $('grid').setAttribute('aria-activedescendant', tiles[cursor].id)
}

function gridKey(e) {
  const tiles = gridTiles()
  // up and down go by position, genre headers leave some rows part full
  const vertical = (way) => {
    const from = tiles[cursor]
    const beyond = tiles.filter((t) => (t.offsetTop - from.offsetTop) * way > 0)
    if (!beyond.length) return 0
    const row =
      way > 0
        ? Math.min(...beyond.map((t) => t.offsetTop))
        : Math.max(...beyond.map((t) => t.offsetTop))
    const off = (t) => Math.abs(t.offsetLeft - from.offsetLeft)
    return (
      tiles.indexOf(
        beyond
          .filter((t) => t.offsetTop === row)
          .sort((a, b) => off(a) - off(b))[0]
      ) - cursor
    )
  }
  const steps = {
    ArrowLeft: -1,
    ArrowRight: 1,
    ArrowUp: tiles.length && vertical(-1),
    ArrowDown: tiles.length && vertical(1),
    Home: -tiles.length,
    End: tiles.length,
  }
  if (e.ctrlKey && e.key.toLowerCase() === 'a') {
    for (const t of tiles) picked.add(albumOf(t).id)
    markPicked()
    e.preventDefault()
    return
  }
  // space is a click, enter plays, the menu key and shift+f10 open the menu
  if (e.key === 'ContextMenu' || (e.key === 'F10' && e.shiftKey)) {
    const box = tiles[cursor]?.getBoundingClientRect()
    if (box)
      openMenu(Number(tiles[cursor].id.slice(5)), box.left + 16, box.top + 16)
    e.preventDefault()
    return
  }
  if (e.key === ' ')
    tiles[cursor]?.dispatchEvent(
      new MouseEvent('click', { shiftKey: e.shiftKey, ctrlKey: e.ctrlKey })
    )
  else if (e.key === 'Enter' && tiles[cursor])
    playAlbum(Number(tiles[cursor].id.slice(5)))
  else if (e.key in steps) {
    if (e.shiftKey && !picked.size) anchor = albumOf(tiles[cursor]).id
    moveCursor(cursor + steps[e.key])
    if (e.shiftKey) select(cursor, e)
    tiles[cursor]?.scrollIntoView({ block: 'nearest' })
  } else return
  $('grid').classList.add('keys')
  e.preventDefault()
}

function renderGrid() {
  const shown = albums.map((a, ai) => ({ a, ai })).filter(({ a }) => matches(a))
  let count = `${shown.length} albums in ${folder}`
  if (scanning)
    count = albums.length
      ? `${count}, checking for changes…`
      : `looking through ${folder}…`
  else if (!albums.length) count = `no music found in ${folder}`
  $('album-count').textContent = count
  $('grid').replaceChildren(
    ...shown.flatMap(({ a, ai }, i) => {
      const art = el('span', { className: 'mu-art' })
      paint(art, a)
      // click finds the album in the tracklist, double click plays it, right click opens its menu
      const pick = (e) => {
        moveCursor(i)
        $('grid').focus({ preventScroll: true })
        if (e.shiftKey || e.ctrlKey || e.metaKey) return select(i, e)
        if (e.detail === 2) return playAlbum(ai)
        clearPicked()
        anchor = a.id
        showInList(ai)
      }
      const tile = el(
        'button',
        {
          className: 'mu-tile',
          id: `tile-${ai}`,
          tabIndex: -1,
          role: 'option',
          onclick: pick,
          oncontextmenu: (e) => {
            e.preventDefault()
            moveCursor(i)
            openMenu(ai, e.clientX, e.clientY)
          },
        },
        art,
        el('span', { className: 'ellipsis', textContent: a.title }),
        el('small', { className: 'ellipsis', textContent: a.artist })
      )
      tile.dataset.album = a.id
      // sorted by genre, each group starts with its name
      if (sortBy !== 'genre' || (i && groupOf(shown[i - 1].a) === groupOf(a)))
        return [tile]
      return [
        el('h2', {
          className: 'group',
          textContent: groupOf(a),
          role: 'presentation',
        }),
        tile,
      ]
    })
  )
  moveCursor(cursor)
  markPicked()
}

// ---- album menu, on right click ----

const size = (bytes) =>
  bytes >= 1e9
    ? `${(bytes / 1e9).toFixed(1)} GB`
    : `${Math.round(bytes / 1e6)} MB`

function closeMenu() {
  $('menu').hidden = true
  state.menu = null
}

// a title, some lines about it, then rows: ready made elements, or [label, action, class, stays open]
function showMenu(x, y, [title, ...info], items) {
  const menu = $('menu')
  menu.replaceChildren(
    el(
      'div',
      { className: 'menu-info soft small' },
      el('b', { className: 'ellipsis', textContent: title }),
      ...info.map((text) => el('div', { textContent: text }))
    ),
    ...items.map((item) => {
      if (item instanceof Node) return item
      const [text, run, className = '', stays = false] = item
      return el('button', {
        textContent: text,
        className,
        role: 'menuitem',
        onclick: () => {
          if (!stays) closeMenu()
          run()
        },
      })
    })
  )
  menu.hidden = false
  // keep it inside the window. near the bottom or right it opens up or left from the mouse
  const flip = x + menu.offsetWidth > innerWidth - 8
  menu.style.left = `${Math.max(8, flip ? Math.min(x, innerWidth - 8) - menu.offsetWidth : x)}px`
  const up = y + menu.offsetHeight > innerHeight - 8
  menu.style.top = `${Math.max(8, up ? Math.min(y, innerHeight - 8) - menu.offsetHeight : y)}px`
  menu.querySelector('button')?.focus({ preventScroll: true })
}

const SCORES = ['No', 'Game', 'Movie']

// a labelled drop down inside a menu
function choice(label, options, value, onchange) {
  return el(
    'label',
    { className: 'menu-pick soft small' },
    label,
    el(
      'select',
      { onchange: (e) => onchange(e.target.value) },
      ...options.map(([v, text]) =>
        el('option', { value: v, textContent: text, selected: v === value })
      )
    )
  )
}

// the official tracklist: find it, say what it found, pick the edition
function lookupRows(a) {
  const busy = looking.has(a.id)
  const rows = [
    [
      busy
        ? 'Asking MusicBrainz…'
        : a.lookup
          ? 'Look up tracks again'
          : 'Find missing tracks',
      () => {
        if (!busy) findTracks(a)
      },
      '',
      true,
    ],
  ]
  const note = (text, className = '') =>
    rows.push(
      el('div', {
        className: `menu-note soft small ${className}`,
        textContent: text,
      })
    )
  if (lookupProblems.has(a.id)) note(lookupProblems.get(a.id), 'warn')
  if (a.lookup) {
    if (a.lookup.doubtful) note('Not sure this is the right edition', 'warn')
    rows.push(
      choice(
        'Edition',
        a.lookup.editions.map((r) => [r.id, r.label]),
        a.lookup.release,
        (id) => {
          if (!looking.has(a.id)) lookup(a, () => app().UseEdition(a.id, id))
        }
      )
    )
    rows.push([
      'Hide missing tracks',
      () => lookup(a, () => app().ForgetTracks(a.id)),
      '',
      true,
    ])
  }
  return rows
}

function openMenu(ai, x, y) {
  const a = albums[ai]
  state.menu = { id: a.id, x, y }
  const fail = (err) => say(`Couldn't do that: ${err}`)
  const have = a.tracks.filter((t) => !t.missing)
  const missing = a.tracks.length - have.length
  const total = have.reduce((sum, t) => sum + t.seconds, 0)
  const info = [
    a.year ? `${a.artist}, ${a.year}` : a.artist,
    `${have.length} ${have.length === 1 ? 'track' : 'tracks'}, ${Math.round(total / 60)} min`,
    `${a.formats}, ${size(a.bytes)}`,
    a.copies
      ? `${a.copies} duplicate ${a.copies === 1 ? 'file' : 'files'} hidden`
      : '',
    missing
      ? `${have.length} downloaded, ${missing} not downloaded`
      : '✓ Downloaded, on this computer',
  ].filter(Boolean)
  showMenu(
    x,
    y,
    [a.title, ...info],
    [
      ['Play', () => playAlbum(ai)],
      choice(
        'Genre',
        [...families, 'None'].map((f) => [f, f]),
        a.family,
        (v) => retag('family', v, [a])
      ),
      choice(
        'Soundtrack',
        SCORES.map((v) => [v, v]),
        a.score,
        (v) => retag('score', v, [a])
      ),
      ...lookupRows(a),
      ['More by this artist', () => openArtist(a.artist)],
      ['Open folder', () => app()?.OpenFolder(a.id).catch(fail)],
      ['Change icon…', () => app()?.ChangeCover(a.id, false).catch(fail)],
      ...(a.art
        ? [['Reset icon', () => app()?.ChangeCover(a.id, true).catch(fail)]]
        : []),
      ...(missing
        ? [
            [
              `Download ${missing} missing from YouTube`,
              () => downloadMissing(a),
            ],
          ]
        : []),
      [
        'Delete…',
        () => say("Delete isn't built yet, nothing was removed"),
        'danger',
      ],
    ]
  )
}

// redraw an open album menu after its album changed
function refreshMenu() {
  if (!state.menu) return
  const ai = albums.findIndex((a) => a.id === state.menu.id)
  if (ai < 0) return closeMenu()
  openMenu(ai, state.menu.x, state.menu.y)
}

function menuKey(e) {
  if (e.target.tagName === 'SELECT') return // arrows change its value
  const items = [...$('menu').querySelectorAll('button, select')]
  const step = { ArrowDown: 1, ArrowUp: -1 }[e.key]
  if (!step) return
  e.preventDefault()
  items[
    (items.indexOf(document.activeElement) + step + items.length) % items.length
  ].focus()
}

// ---- play next: a queue that only lasts while muon is open ----

function enqueue(id, first) {
  state.queue[first ? 'unshift' : 'push'](id)
  renderQueue()
}

function renderQueue() {
  $('queue').hidden = !state.queue.length
  $('queue-list').replaceChildren(
    ...state.queue.map((id, i) => {
      const at = find(id)
      return el(
        'div',
        { className: 'queued' },
        el('span', {
          className: 'ellipsis',
          textContent: at ? albums[at.album].tracks[at.track].name : 'gone',
        }),
        el('button', {
          textContent: '✕',
          tabIndex: -1,
          ariaLabel: 'Remove from queue',
          onclick: () => {
            state.queue.splice(i, 1)
            renderQueue()
          },
        })
      )
    })
  )
  renderRows(true) // the list got shorter or taller
}

function openTrackMenu(ai, k, x, y) {
  const a = albums[ai]
  const t = a.tracks[k]
  state.menu = null
  showMenu(
    x,
    y,
    [t.name, t.missing ? 'Not downloaded' : a.title],
    [
      ...(t.playable
        ? [
            ['Play', () => playTrack(ai, k)],
            ['Play next', () => enqueue(t.id, true)],
            ['Add to queue', () => enqueue(t.id, false)],
          ]
        : []),
      ...(t.missing
        ? [['Find on YouTube…', () => searchYouTube(t, x, y)]]
        : []),
      ['Album menu…', () => openMenu(ai, x, y)],
    ]
  )
}

// ---- an artist's releases, in artists ----

// titles compared by letters and numbers. symbol-only ones keep their symbols
const squash = (s) => {
  const low = s.toLowerCase().replace(/[✝✞✟]/g, '†')
  return low.replace(/[^\p{L}\p{N}]/gu, '') || low.trim()
}

// the album in your library that is this release, if any
function owned(work, artist) {
  const title = squash(work.title)
  const who = squash(artist)
  return albums.findIndex(
    (a) =>
      squash(a.title) === title &&
      (squash(a.artist).includes(who) || a.artist === 'Various artists')
  )
}

let artistAsk = 0 // only the newest search gets drawn

async function showArtist(name, id = '', fresh = false) {
  const ask = ++artistAsk
  $('artist-name').value = name
  $('artist').replaceChildren(
    el('p', {
      className: 'soft',
      textContent: `Asking MusicBrainz about ${name}… it can take a little while`,
    })
  )
  let view
  try {
    view = await app().ArtistWorks(name, id, fresh)
  } catch (err) {
    if (ask === artistAsk)
      $('artist').replaceChildren(
        el('p', { className: 'warn', textContent: String(err) })
      )
    return
  }
  if (ask !== artistAsk) return
  const { artist, others, works } = view
  const parts = [
    el('h2', { textContent: artist.name }),
    el('p', {
      className: 'soft small',
      textContent: [artist.note, `${works.length} releases on MusicBrainz`]
        .filter(Boolean)
        .join(' · '),
    }),
    el(
      'div',
      { className: 'chips' },
      el('button', {
        className: 'mu-chip',
        textContent: 'Refresh',
        onclick: () => showArtist(name, artist.id, true),
      }),
      ...others
        .filter((o) => o.id !== artist.id)
        .slice(0, 4)
        .map((o) =>
          el('button', {
            className: 'mu-chip',
            textContent: `Or ${o.name}${o.note ? ` (${o.note})` : ''}?`,
            onclick: () => showArtist(name, o.id),
          })
        )
    ),
  ]
  let group = ''
  for (const work of works) {
    if (work.group !== group)
      parts.push(el('h3', { textContent: (group = work.group) }))
    const ai = owned(work, artist.name)
    parts.push(
      el(
        'button',
        {
          className: ai < 0 ? 'work missing' : 'work',
          title:
            ai < 0 ? 'Not downloaded. Click for its tracks' : 'In your library',
          onclick: (e) => {
            if (ai < 0) return toggleRelease(work, artist.name, e.currentTarget)
            showScreen('library')
            openWork(work, artist.name)
          },
        },
        el('small', { textContent: work.year }),
        el('span', {
          className: 'ellipsis',
          textContent: work.with
            ? `${work.title} (with ${work.with})`
            : work.title,
        }),
        el('small', {
          className: ai < 0 ? 'tag' : 'have',
          textContent: ai < 0 ? 'not downloaded' : '✓ yours',
        })
      )
    )
  }
  $('artist').replaceChildren(...parts)
}

function openArtist(name, id = '') {
  showScreen('artists')
  showArtist(name, id)
}

// ---- discover: artists who sound like what's playing, from listenbrainz ----

let seedArtist = '' // who's playing, if it's someone who can be looked up
let similarFor = null // who the list on screen is about

async function suggest(retry = false) {
  const who = seedArtist
  if (who === similarFor && !retry) return
  similarFor = who
  const box = $('similar')
  const note = (text, className = 'soft small') =>
    el('p', { className, textContent: text })
  if (!who)
    return box.replaceChildren(
      note('Play something with a known artist to get suggestions.')
    )
  if (!app()) return box.replaceChildren()
  box.replaceChildren(note(`Asking ListenBrainz who sounds like ${who}…`))
  let found
  try {
    found = await app().SimilarArtists(who)
  } catch (err) {
    if (who !== similarFor) return
    return box.replaceChildren(
      note(String(err), 'warn'),
      el('button', {
        className: 'mu-chip',
        textContent: 'Try again',
        onclick: () => suggest(true),
      })
    )
  }
  if (who !== similarFor) return // the song moved on
  if (!found.length)
    return box.replaceChildren(
      note(`ListenBrainz doesn't know anyone like ${who} yet.`)
    )
  box.replaceChildren(
    el('h3', { textContent: `Sounds like ${who}` }),
    ...found.map((s) => {
      const mine = albums.some((a) => squash(a.artist) === squash(s.name))
      return el(
        'button',
        {
          className: 'work',
          title: 'See their releases',
          onclick: () => openArtist(s.name, s.id),
        },
        el('span', { className: 'ellipsis', textContent: s.name }),
        el('small', {
          className: 'have',
          textContent: mine ? '✓ in your library' : '',
        })
      )
    })
  )
}

// ---- add: a link in, an album out ----

const addStatus = (text, warn) =>
  Object.assign($('add-status'), {
    textContent: text,
    className: warn ? 'warn small' : 'soft small',
  })

async function checkLink() {
  const url = $('add-url').value.trim()
  if (!url) return
  addStatus('Looking at the link…')
  $('add-items').replaceChildren()
  try {
    const link = await app().InspectLink(url)
    if ($('add-url').value.trim() !== url) return
    $('add-chapters').checked = link.chapters
    addStatus(
      `${link.title}, by ${link.by || 'someone'}. ${link.items.length} ${link.chapters ? 'chapters' : link.items.length === 1 ? 'video' : 'videos'}.`
    )
    $('add-items').replaceChildren(
      ...link.items.map((item, i) =>
        el(
          'div',
          { className: 'work' },
          el('small', { textContent: i + 1 }),
          el('span', { className: 'ellipsis', textContent: item.title }),
          el('small', { textContent: item.seconds ? clock(item.seconds) : '' })
        )
      )
    )
  } catch (err) {
    addStatus(String(err), true)
  }
}

function grabLink() {
  const url = $('add-url').value.trim()
  if (!url) return
  const chapters = $('add-chapters').checked,
    album = $('add-album').value.trim(),
    artist = $('add-artist').value.trim()
  addStatus(working ? 'Queued, after the current download' : 'Starting…')
  queueJob({
    id: `link:${url}`,
    name: album || url,
    about: 'from a link',
    run: async (job) => {
      try {
        const summary = await app().GrabLink(url, chapters, album, artist)
        addStatus(summary)
        return summary
      } catch (err) {
        addStatus(String(err), true)
        throw err
      }
    },
  })
}

// ---- a release you don't have: its tracks, ready to download ----

let release = null // { work, view } of the one opened under its row

async function toggleRelease(work, artist, row) {
  const closing =
    release?.work.id === work.id && row.nextSibling?.id === 'release'
  $('release')?.remove()
  release = closing ? null : { work }
  if (closing) return
  row.after(el('div', { className: 'release soft small', id: 'release' }))
  renderRelease()
  try {
    const view = await app().Release(work.id, artist, work.title)
    if (release?.work.id !== work.id) return
    release.view = view
  } catch (err) {
    if (release?.work.id !== work.id) return
    release.problem = String(err)
  }
  renderRelease()
}

function renderRelease() {
  const box = $('release')
  if (!box || !release) return
  const link = el('button', {
    className: 'mu-chip',
    textContent: 'MusicBrainz page',
    onclick: () =>
      window.runtime.BrowserOpenURL(
        `https://musicbrainz.org/release-group/${release.work.id}`
      ),
  })
  const { view, problem } = release
  if (!view)
    return box.replaceChildren(
      el('div', { textContent: problem ?? 'Fetching the tracks…' }),
      link
    )
  // once a file has landed, the library's copy of the album is the truth
  const a = albums.find((al) => al.id === view.id) ?? view
  const missing = a.tracks.filter((t) => t.missing)
  const actions = [
    ...(missing.length
      ? [
          el('button', {
            className: 'mu-chip',
            textContent: `Download ${missing.length === a.tracks.length ? 'all' : 'the other'} ${missing.length} from YouTube`,
            onclick: () => downloadMissing(a),
          }),
        ]
      : []),
    link,
  ]
  if (a.lookup?.editions.length > 1) {
    actions.push(
      choice(
        'Edition',
        a.lookup.editions.map((r) => [r.id, r.label]),
        a.lookup.release,
        async (id) => {
          try {
            await app().UseEdition(view.id, id)
            release.view = await app().Release(
              release.work.id,
              view.artist,
              view.title
            )
            await loadLibrary()
          } catch (err) {
            say(String(err))
          }
          renderRelease()
        }
      )
    )
  }
  box.replaceChildren(
    el('div', { className: 'chips' }, ...actions),
    ...notes(a.tracks),
    ...a.tracks.map((t, k) =>
      el(
        'button',
        {
          className: t.missing
            ? `work missing${jobFor(t.id) ? ' busy' : ''}`
            : 'work',
          title: t.missing ? 'Not downloaded, click to find it' : 'Play',
          onclick: (e) =>
            t.missing
              ? findOnYouTube(t, e.currentTarget)
              : playTrack(albums.indexOf(a), k),
        },
        el('small', { textContent: k + 1 }),
        el('span', { className: 'ellipsis', textContent: t.name }),
        el('small', { textContent: t.seconds ? clock(t.seconds) : '' }),
        t.missing
          ? stateTag(t)
          : el('small', { className: 'have', textContent: '✓ yours' })
      )
    )
  )
}

// show an owned release in the grid and the track list
function openWork(work, artist) {
  const ai = owned(work, artist)
  if (ai < 0) return
  if (!matches(albums[ai])) document.querySelector('#chips button').click() // back to All
  $(`tile-${ai}`)?.scrollIntoView({ block: 'center' })
  showInList(ai)
}

// ---- getting them from youtube. only ever on a click ----

// what a missing track is up to
function stateTag(t) {
  const job = jobFor(t.id)
  if (job?.state === 'working')
    return el(
      'small',
      { className: 'tag' },
      el('span', { className: 'spin' }),
      ' downloading'
    )
  if (job)
    return el('small', {
      className: 'tag',
      textContent: paused ? 'paused' : 'queued',
    })
  if (failed.get(t.id) === PICK)
    return el('small', { className: 'tag pick', textContent: 'pick one' })
  return el('small', {
    className: 'tag',
    textContent: failed.has(t.id) ? "didn't download" : 'not downloaded',
  })
}

// being unsure isn't an error, it just wants a choice
const PICK = "No match I'm sure of, click it to pick one"

// one tidy box for the whole album, not a line per track
function notes(tracks) {
  const stuck = tracks.filter(
    (t) => t.missing && failed.has(t.id) && !jobFor(t.id)
  )
  const picks = stuck.filter((t) => failed.get(t.id) === PICK).length
  const why = new Map()
  for (const t of stuck.filter((t) => failed.get(t.id) !== PICK))
    why.set(failed.get(t.id), [...(why.get(failed.get(t.id)) ?? []), t.name])
  const lines = [
    ...(picks
      ? [
          el('div', {
            textContent: `${picks === 1 ? 'One track needs' : `${picks} tracks need`} you to pick the video. Click ${picks === 1 ? 'it' : 'each one'} to choose.`,
          }),
        ]
      : []),
    ...[...why].map(([reason, names]) =>
      el('div', {
        className: 'warn',
        title: names.join('\n'),
        textContent: `${names.length === 1 ? names[0] : `${names.length} tracks`} didn't download: ${reason}`,
      })
    ),
  ]
  return lines.length ? [el('div', { className: 'notes' }, ...lines)] : []
}

const failed = new Map() // why the last try didn't work, by track id

function findOnYouTube(t, near) {
  const box = near.getBoundingClientRect()
  searchYouTube(t, box.left, box.bottom)
}

// a menu of the likeliest videos
async function searchYouTube(t, x, y) {
  if (jobFor(t.id)) return
  state.menu = null
  const open = (title, items) => showMenu(x, y, [t.name, title], items)
  open(
    working
      ? 'Searching YouTube after the current download…'
      : 'Searching YouTube…',
    [['Cancel', () => {}]]
  )
  const waiting = $('menu').firstChild
  let hits
  try {
    hits = await app().SearchYouTube(t.id)
  } catch (err) {
    // say why right in the menu, or it sits on "Searching" for ever
    if ($('menu').hidden || $('menu').firstChild !== waiting)
      return say(String(err))
    return open(String(err), [['Close', () => {}]])
  }
  if ($('menu').hidden || $('menu').firstChild !== waiting) return // closed or moved on
  const why =
    failed.has(t.id) && failed.get(t.id) !== PICK
      ? `Last try failed: ${failed.get(t.id)}`
      : ''
  open(
    [why, hits.length ? 'Pick one to download' : 'No good match on YouTube']
      .filter(Boolean)
      .join('. '),
    [
      ...hits.flatMap((h, i) => [
        [
          `${i === 0 && h.sure ? '★ ' : ''}${h.title} · ${h.channel} · ${clock(h.seconds)}`,
          () => download(t, h.id),
        ],
      ]),
      ...(hits.length
        ? [
            [
              'Listen to the top one in your browser',
              () =>
                window.runtime.BrowserOpenURL(
                  `https://www.youtube.com/watch?v=${hits[0].id}`
                ),
              '',
              true,
            ],
          ]
        : []),
      ['Cancel', () => {}],
    ]
  )
}

// one at a time, youtube doesn't allow more. jobs wait their turn here
const jobs = [] // {id, name, about, state, note, run}
let working = false
let paused = false // youtube said no, nothing runs until you press try again
const isBlocked = (err) => String(err).includes('not a bot')
const jobFor = (id) =>
  jobs.find(
    (j) => j.id === id && (j.state === 'waiting' || j.state === 'working')
  )

function queueJob(job) {
  if (jobFor(job.id)) return
  if (!working && !paused) jobs.length = 0 // the last batch is over
  failed.delete(job.id)
  jobs.push({ ...job, state: 'waiting', note: '' })
  work()
}

async function work() {
  renderJobs()
  changed()
  if (working || paused) return
  working = true
  let job
  while ((job = jobs.find((j) => j.state === 'waiting'))) {
    job.state = 'working'
    renderJobs()
    changed()
    try {
      job.note = await job.run(job)
      job.state = 'done'
    } catch (err) {
      if (isBlocked(err)) {
        // keep it in the queue and stop asking
        Object.assign(job, { state: 'waiting', note: '' })
        paused = true
        say(String(err))
        break
      }
      job.note = String(err)
      job.state = job.note === PICK ? 'pick' : 'failed'
      failed.set(job.id, job.note)
    }
  }
  working = false
  const bad = jobs.filter(
    (j) => j.state === 'failed' || j.state === 'pick'
  ).length
  if (jobs.length && !paused)
    say(
      bad
        ? `${jobs.length - bad} of ${jobs.length} downloaded, the rest say why`
        : 'Downloads finished'
    )
  renderJobs()
  changed()
}

// ---- settings ----

let settings = { browsers: [], browser: '', login: false }

async function loadSettings() {
  if (!app()) return
  settings = await app().Settings()
  $('folder-path').textContent = settings.folder
  $('folder-standard').hidden = settings.standard
  $('login').checked = settings.login
  $('login').disabled = !settings.browsers.length
  $('browser').replaceChildren(
    ...settings.browsers.map((b) =>
      el('option', {
        value: b.id,
        textContent: b.name,
        selected: b.id === settings.browser,
      })
    )
  )
  $('browser-warn').textContent = settings.browsers.length
    ? browserNow()?.warn || ''
    : 'muon found no browser it can sign in with'
}

const browserNow = () =>
  settings.browsers.find((b) => b.id === settings.browser)

// signing in with your browser when youtube blocks muon. off until you turn it on
async function setSignIn(on, browser = settings.browser) {
  try {
    await app().SetSignIn(on, browser)
  } catch (err) {
    say(String(err))
  }
  await loadSettings()
}

async function checkYtDlp() {
  const status = $('ytdlp-status')
  status.textContent = 'Checking…'
  $('ytdlp-update').hidden = true
  let old = false
  try {
    const v = await app().YtDlpVersion()
    old = v.outdated
    status.textContent = old
      ? `${v.installed} installed, ${v.latest} is out`
      : `Up to date (${v.installed})`
  } catch (err) {
    status.textContent = String(err)
  }
  $('ytdlp-update').hidden = !old
  stale.ytdlp = old
  dotSettings()
}

// a dot on the tab when yt-dlp or muon itself has a newer version
const stale = { ytdlp: false, muon: false }
const dotSettings = () =>
  ($('tab-settings').textContent =
    stale.ytdlp || stale.muon ? 'Settings •' : 'Settings')

async function checkUpdate() {
  const status = $('update-status')
  let u
  try {
    u = await app().CheckUpdate()
  } catch (err) {
    status.textContent = `Couldn't check for a new version: ${err}`
    return
  }
  $('update-check').checked = u.check
  stale.muon = !!u.latest
  dotSettings()
  $('update-get').hidden = !u.latest
  $('update-get').onclick = () => window.runtime.BrowserOpenURL(u.url)
  if (u.latest) {
    status.textContent = `muon ${u.latest} is out, you have ${u.current}`
    say(`muon ${u.latest} is out, see Settings`)
  } else if (u.current === 'dev') {
    status.textContent = 'You built this one yourself, so it has no version'
  } else {
    status.textContent = u.check
      ? `Up to date (${u.current})`
      : `You have ${u.current}`
  }
}

async function updateYtDlp() {
  $('ytdlp-update').disabled = true
  $('ytdlp-status').textContent =
    'Updating, this waits for any download to finish…'
  try {
    const said = await app().UpdateYtDlp()
    await checkYtDlp()
    $('ytdlp-status').textContent += `. ${said}`
  } catch (err) {
    $('ytdlp-status').textContent = String(err)
  }
  $('ytdlp-update').disabled = false
}

// the small bar by the minimise button, and the list it opens
function renderJobs() {
  const over = jobs.filter(
    (j) => !['waiting', 'working'].includes(j.state)
  ).length
  const button = $('jobs')
  button.hidden = !jobs.length
  if (!jobs.length) $('jobs-list').hidden = true
  if (!jobs.length) paused = false
  $('jobs-count').textContent = paused
    ? `paused ${over}/${jobs.length}`
    : `${over}/${jobs.length}`
  $('jobs-bar').value = jobs.length ? over / jobs.length : 0
  button.classList.toggle('working', working)
  const waiting = jobs.filter((j) => j.state === 'waiting').length
  $('jobs-list').replaceChildren(
    el('h2', { textContent: 'Downloads' }),
    ...(paused
      ? [
          el('p', {
            className: 'warn small',
            textContent:
              "YouTube wants to check you're not a bot, so downloads are paused. Waiting a while usually helps.",
          }),
          el('button', {
            className: 'mu-chip',
            textContent: 'Try again',
            onclick: (e) => {
              e.stopPropagation()
              paused = false
              work()
            },
          }),
          ...(settings.login || !browserNow()
            ? []
            : [
                el('button', {
                  className: 'mu-chip',
                  textContent: `Use my ${browserNow().name} login`,
                  title: 'Google can ban the account you are signed in with',
                  onclick: async (e) => {
                    e.stopPropagation()
                    await setSignIn(true)
                    paused = false
                    work()
                  },
                }),
                el('p', {
                  className: 'soft small',
                  textContent:
                    'Signs in only when YouTube blocks muon. Google can ban that account, even for good.',
                }),
              ]),
        ]
      : []),
    ...(waiting
      ? [
          el('button', {
            className: 'mu-chip',
            textContent: `Cancel the ${waiting} waiting`,
            onclick: (e) => {
              e.stopPropagation()
              dropWaiting()
            },
          }),
        ]
      : []),
    ...jobs.map((j) =>
      el(
        'div',
        { className: `job ${j.state}` },
        el('span', {
          className: j.state === 'working' ? 'spin' : 'mark',
          textContent: {
            waiting: '…',
            working: '',
            done: '✓',
            failed: '!',
            pick: '?',
          }[j.state],
        }),
        el(
          'div',
          {},
          el('div', { className: 'ellipsis', textContent: j.name }),
          el('small', {
            className: 'ellipsis',
            title: j.note,
            textContent: j.note || j.about,
          })
        ),
        ...(j.state === 'waiting'
          ? [
              el('button', {
                className: 'mu-chip',
                textContent: 'Remove',
                onclick: (e) => {
                  e.stopPropagation()
                  jobs.splice(jobs.indexOf(j), 1)
                  renderJobs()
                  changed()
                },
              }),
            ]
          : [])
      )
    )
  )
}

function dropWaiting() {
  for (let i = jobs.length - 1; i >= 0; i--)
    if (jobs[i].state === 'waiting') jobs.splice(i, 1)
  renderJobs()
  changed()
}

// the album a missing track belongs to, for the list
const albumTitleFor = (t) =>
  [...albums, ...(release?.view ? [release.view] : [])].find(
    (a) => a.id === t.id.split(':')[1]
  )?.title ?? ''

const fetchTrack = async (t, video) => {
  await app().DownloadTrack(t.id, video)
  return 'Saved'
}

function download(t, video) {
  queueJob({
    id: t.id,
    name: t.name,
    about: albumTitleFor(t),
    run: () => fetchTrack(t, video),
  })
}

// one uploader with the whole album beats hunting track by track
function pickAlbum(tracks, found) {
  // the artist's own videos often run a little long, anyone else's must match closely
  const fits = (t, h) =>
    !h.other &&
    (!t.seconds || Math.abs(h.seconds - t.seconds) <= (h.official ? 10 : 3))
  const hits = (t) => (Array.isArray(found.get(t.id)) ? found.get(t.id) : [])
  const channels = new Map() // name -> { count, official }
  for (const t of tracks) {
    for (const name of new Set(
      hits(t)
        .filter((h) => fits(t, h))
        .map((h) => h.channel)
    )) {
      const c = channels.get(name) ?? {
        count: 0,
        official: hits(t).find((h) => h.channel === name).official,
      }
      channels.set(name, { ...c, count: c.count + 1 })
    }
  }
  // the artist with a couple of them, or a stranger only if they have every one
  const [uploader] =
    [...channels]
      .filter(([, c]) =>
        c.official ? c.count >= 2 : c.count === tracks.length && c.count >= 3
      )
      .sort(
        ([, x], [, y]) => y.official - x.official || y.count - x.count
      )[0] ?? []
  return new Map(
    tracks.map((t) => [
      t.id,
      hits(t).find((h) => h.channel === uploader && fits(t, h)) ??
        hits(t).find((h) => h.sure),
    ])
  )
}

// searches the whole album, then asks before downloading anything
async function downloadMissing(a) {
  const box = $('confirm')
  if (box.open) return
  const wanted = a.tracks.filter((t) => t.missing && !jobFor(t.id))
  const asked = {} // closing the box, even mid search, ends this round
  box.asked = asked
  const status = el('p', { className: 'soft', role: 'status' })
  const close = el('button', {
    className: 'mu-chip',
    textContent: 'Cancel',
    onclick: () => box.close(),
  })
  box.replaceChildren(
    el('h2', { textContent: a.title }),
    status,
    el('div', { className: 'chips' }, close)
  )
  box.showModal()
  const found = new Map()
  for (const [i, t] of wanted.entries()) {
    status.textContent = `Finding videos, ${i + 1} of ${wanted.length}${working ? ', between downloads' : ''}…`
    found.set(
      t.id,
      await app()
        .SearchYouTube(t.id)
        .catch((err) => String(err))
    )
    if (box.asked !== asked || !box.open) return
    if (isBlocked(found.get(t.id))) {
      status.textContent = `${found.get(t.id)}. Waiting a while usually helps.`
      status.className = 'warn'
      box.replaceChildren(
        el('h2', { textContent: a.title }),
        status,
        el(
          'div',
          { className: 'chips' },
          el('button', {
            className: 'mu-btn mu-btn--primary',
            textContent: 'Try again',
            onclick: () => {
              box.close()
              downloadMissing(a)
            },
          }),
          close
        )
      )
      return
    }
  }

  const picks = pickAlbum(wanted, found)
  const go = el('button', { className: 'mu-btn mu-btn--primary' })
  const rows = wanted.map((t) => {
    const hits = Array.isArray(found.get(t.id)) ? found.get(t.id) : []
    const select = el(
      'select',
      { ariaLabel: `Video for ${t.name}` },
      el('option', {
        value: '',
        textContent: hits.length
          ? 'Skip this one'
          : typeof found.get(t.id) === 'string'
            ? found.get(t.id)
            : 'Nothing found',
      }),
      ...hits.map((h) =>
        el('option', {
          value: h.id,
          textContent: `${h.channel} · ${clock(h.seconds)} · ${h.title}`,
        })
      )
    )
    select.value = picks.get(t.id)?.id ?? ''
    const listen = el('button', {
      className: 'mu-chip',
      textContent: 'Listen',
      title: 'Opens in your browser',
      onclick: () =>
        window.runtime.BrowserOpenURL(
          `https://www.youtube.com/watch?v=${select.value}`
        ),
    })
    const row = el(
      'div',
      { className: 'choice' },
      el('div', { className: 'ellipsis', textContent: t.name }),
      el('small', {
        className: 'soft',
        textContent: t.seconds ? `record: ${clock(t.seconds)}` : '',
      }),
      select,
      listen
    )
    return { t, select, listen, row }
  })
  const count = () => {
    for (const r of rows) r.listen.disabled = !r.select.value
    const n = rows.filter((r) => r.select.value).length
    go.textContent = `Download ${n}`
    go.disabled = !n
  }
  for (const r of rows) r.select.onchange = count
  go.onclick = () => {
    box.close()
    for (const { t, select } of rows) {
      if (select.value) download(t, select.value)
      else failed.set(t.id, PICK)
    }
    changed()
  }
  status.textContent =
    'Check these before they download. Change or skip any of them.'
  count()
  box.replaceChildren(
    el('h2', { textContent: a.title }),
    status,
    ...rows.map((r) => r.row),
    el('div', { className: 'chips' }, go, close)
  )
}

// ---- missing tracks, from musicbrainz ----

const looking = new Set() // album ids being looked up
const lookupProblems = new Map()

async function lookup(a, run) {
  looking.add(a.id)
  lookupProblems.delete(a.id)
  refreshMenu()
  try {
    await run()
  } catch (err) {
    lookupProblems.set(a.id, String(err))
    say(String(err))
  }
  looking.delete(a.id)
  await loadLibrary()
}

const findTracks = (a) => lookup(a, () => app().FindTracks(a.id))

// ---- all tracks: only the rows on screen exist ----

let firstRow = -1
const stopListGlide = dragScroll($('list'))

function renderRows(force) {
  const list = $('list')
  const start = Math.max(0, Math.floor(list.scrollTop / ROW) - 4)
  if (!force && start === firstRow) return
  firstRow = start
  const count = Math.ceil(list.clientHeight / ROW) + 8
  $('rows').replaceChildren(
    ...rows.slice(start, start + count).map((r, n) => {
      const a = albums[r.ai]
      const line = el('button', { className: 'mu-line', tabIndex: -1 })
      line.style.top = `${(start + n) * ROW}px`
      if (r.head) {
        line.classList.add('mu-line--album')
        line.append(el('span', { textContent: `${a.title}, ${a.artist}` }))
        line.classList.toggle('picked', picked.has(a.id))
        line.onclick = (e) => {
          const i = revealInGrid(r.ai)
          if (e.shiftKey || e.ctrlKey || e.metaKey)
            return i >= 0 && select(i, e)
          if (e.detail !== 1) return playAlbum(r.ai) // double click, or enter
          clearPicked()
          anchor = a.id
        }
        line.oncontextmenu = (e) => {
          e.preventDefault()
          openMenu(r.ai, e.clientX, e.clientY)
        }
        return line
      }
      const t = a.tracks[r.k]
      if (!state.file && r.ai === state.album && r.k === state.track)
        line.setAttribute('aria-current', 'true')
      if (t.missing) {
        line.classList.add('missing')
        line.classList.toggle('busy', Boolean(jobFor(t.id)))
        line.title = 'Not downloaded, double click to find it'
      }
      line.append(
        el('span', { textContent: `${r.k + 1}. ${t.name}` }),
        ...(t.missing ? [stateTag(t)] : []),
        // stars if tauon has a rating, else a heart if it's loved
        el('small', {
          className: 'stars',
          textContent: t.rating ? '★'.repeat(t.rating) : t.loved ? '♥' : '',
          ariaLabel: t.rating
            ? `${t.rating} of 5 stars`
            : t.loved
              ? 'Loved'
              : '',
        }),
        el('small', {
          className: 'plays',
          textContent: t.plays ? t.plays.toFixed(1) : '',
          title: "Plays, to the nearest tenth: Tauon's listening plus muon's",
        })
      )
      // one click shows its album, two play it. detail counts the clicks, 0 is enter
      line.onclick = (e) => {
        if (e.detail === 1) return revealInGrid(r.ai)
        if (e.detail === 2 || e.detail === 0)
          return t.missing ? findOnYouTube(t, line) : playTrack(r.ai, r.k)
      }
      line.oncontextmenu = (e) => {
        e.preventDefault()
        openTrackMenu(r.ai, r.k, e.clientX, e.clientY)
      }
      return line
    })
  )
}

// glide the list so an album's header is at the top
function showInList(ai) {
  stopListGlide()
  const top = rows.findIndex((r) => r.head && r.ai === ai) * ROW
  $('list').scrollTo({ top, behavior: stillPlease() ? 'auto' : 'smooth' })
}

// ---- playback ----

function playTrack(album, k, remember = true, queued = false) {
  const t = albums[album]?.tracks[k]
  if (!t) return
  if (!t.playable)
    return say(
      t.missing
        ? `Not downloaded yet: ${t.name}`
        : `Needs ffmpeg installed: ${t.name}`
    )
  // clicks crossfade. running out only does if you asked, and a loop never does
  const fade = !state.auto || (state.fadeNext && track()?.id !== t.id)
  if (remember && track())
    state.history = [...state.history, track().id].slice(-50)
  if (!queued) state.from = null // picking something yourself carries on from there
  Object.assign(state, {
    album,
    track: k,
    playing: true,
    seconds: 0,
    file: null,
    loaded: true,
    armed: false,
    tail: false,
    notice: '',
  })
  state.serial++
  app()
    ?.PlayTrack(t.id, fade)
    .catch((err) => {
      state.playing = state.loaded = false
      say(`Couldn't play ${t.name}: ${err}`)
    })
  changed()
}

// start an album at its first song that's here
// scrolls the grid to an album, returns which card it is
function revealInGrid(ai) {
  if (state.screen !== 'library') showScreen('library')
  if (!matches(albums[ai])) document.querySelector('#chips button').click() // back to All
  const i = gridTiles().indexOf($(`tile-${ai}`))
  if (i < 0) return i
  moveCursor(i)
  $(`tile-${ai}`).scrollIntoView({
    block: 'center',
    behavior: stillPlease() ? 'auto' : 'smooth',
  })
  return i
}

const playAlbum = (ai) =>
  playTrack(
    ai,
    Math.max(
      0,
      albums[ai].tracks.findIndex((t) => t.playable)
    )
  )

let noticeTimer
function say(message) {
  state.notice = message
  renderPlayer()
  clearTimeout(noticeTimer) // the artist line comes back after a bit
  noticeTimer = setTimeout(() => {
    state.notice = ''
    renderPlayer()
  }, 5000)
}

// where a track id lives now, as { album, track }
function find(id) {
  for (let album = 0; album < albums.length; album++) {
    const k = albums[album].tracks.findIndex((t) => t.id === id)
    if (k >= 0) return { album, track: k }
  }
  return null
}

const gcd = (a, b) => (b ? gcd(b, a % b) : a)

// where "next" goes. both shuffles step by a stride that shares no factor with the
// list length, so nothing repeats until everything has played. unplayable files are passed over
function following(here = state) {
  const flat =
    state.shuffle === 2
      ? rows.filter((r) => !r.head).map((r) => ({ album: r.ai, track: r.k }))
      : albums[here.album].tracks.map((_, k) => ({
          album: here.album,
          track: k,
        }))
  const n = flat.length
  let step = 1
  if (state.shuffle)
    step =
      (state.shuffle === 2 ? [977, 983, 991] : [3, 5, 7]).find(
        (x) => gcd(x, n) === 1
      ) || 1
  let at = flat.findIndex(
    (r) => r.album === here.album && r.track === here.track
  )
  for (let tries = 0; tries < n; tries++) {
    at = (at + step) % n
    if (albums[flat[at].album].tracks[flat[at].track].playable) return flat[at]
  }
  return null
}

// where normal playback carries on from: not the queued song, the one before it
const resumeAt = () => (state.from && find(state.from)) || state

function skip() {
  if (!track()) return
  while (state.queue.length) {
    const next = find(state.queue.shift())
    renderQueue()
    if (!next || !albums[next.album].tracks[next.track].playable) continue
    const from = state.from || track().id
    playTrack(next.album, next.track, true, true)
    state.from = from
    return
  }
  const to = following(resumeAt())
  state.from = null
  if (!to) return
  playTrack(to.album, to.track)
  if (state.shuffle === 2) showInList(to.album)
}

function back() {
  if (!track()) return
  const n = albums[state.album].tracks.length
  const to = find(state.history.pop()) || {
    album: state.album,
    track: (state.track + n - 1) % n,
  }
  const moved = to.album !== state.album
  playTrack(to.album, to.track, false)
  if (moved) showInList(to.album)
}

// does something play after this track on its own?
function carriesOn() {
  const at = resumeAt()
  return (
    state.queue.length > 0 ||
    state.repeat > 0 ||
    state.shuffle > 0 ||
    albums[at.album].tracks.slice(at.track + 1).some((t) => t.playable)
  )
}

// is the next thing this same track again?
function loops() {
  if (state.queue.length) return false
  if (state.repeat === 2) return true
  const to = following(resumeAt())
  return !!to && to.album === state.album && to.track === state.track
}

// a track is running out on its own
function ended() {
  state.auto = true
  if (!carriesOn()) {
    Object.assign(state, { playing: false, loaded: false, seconds: 0 })
    renderPlayer()
  } else if (state.repeat === 2 && !state.queue.length)
    playTrack(state.album, state.track, false)
  else skip()
  state.auto = false
}

function toggle() {
  if (!state.file && !state.loaded)
    return playTrack(state.album, state.track, false)
  state.playing = !state.playing
  app()?.Toggle()
  renderPlayer()
}

// while dragging, the bar follows the mouse but the sound only jumps now and then
let scrubbing = false
let seekWanted = null // the newest place asked for, in ms
let seekBusy = false

async function sendSeek() {
  if (seekBusy) return // the running one picks up the newest when it's done
  seekBusy = true
  while (seekWanted !== null) {
    const ms = seekWanted
    seekWanted = null
    await app()?.Seek(ms)
    // give it a moment to be heard. letting go of the mouse skips the wait
    for (let n = 0; n < 6 && scrubbing; n++)
      await new Promise((r) => setTimeout(r, 50))
  }
  seekBusy = false
}

function seek(percent) {
  if (!state.file && !state.loaded) return renderTime()
  state.seconds = (length() * percent) / 100
  state.tail = length() > 0 && state.seconds >= length() - 3
  state.armed = true // so it still moves on if you drop it right at the end
  // stop just short of the end: some formats ignore a jump past it
  seekWanted = Math.round(
    Math.max(
      0,
      length() ? Math.min(state.seconds, length() - 1) : state.seconds
    ) * 1000
  )
  sendSeek()
  renderTime()
}

// ---- player bar ----

// the loudness along a track, fetched from go the first time it plays
const waves = new Map() // track id -> levels 0 to 100, empty while it loads

function levelsFor(t) {
  if (!t || t.missing || state.file) return []
  if (!waves.has(t.id)) {
    waves.set(t.id, [])
    app()
      ?.Waveform(t.id)
      .then((levels) => {
        waves.set(t.id, levels)
        renderWave()
      })
      .catch((err) => console.error('waveform', String(err))) // no ffmpeg, or a format it can't read
  }
  return waves.get(t.id)
}

// lines are always 4px apart. a wider window samples the track more finely
function renderWave() {
  const levels = levelsFor(track())
  for (const box of all('[data-wave]')) {
    const width = box.clientWidth
    if (!width) continue
    const count = Math.floor(width / 4)
    let d = ''
    for (let n = 0; n < count; n++) {
      const from = Math.floor((n * levels.length) / count)
      const part = levels.slice(
        from,
        Math.max(from + 1, Math.floor(((n + 1) * levels.length) / count))
      )
      const h = Math.max(
        1,
        (part.reduce((sum, v) => sum + v, 0) / (part.length || 1)) * 0.19
      )
      d += `M${n * 4 + 2} ${(20 - h).toFixed(1)}V${(20 + h).toFixed(1)}`
    }
    box
      .querySelectorAll('svg')
      .forEach((s) => s.setAttribute('viewBox', `0 0 ${width} 40`))
    box.querySelectorAll('path').forEach((p) => p.setAttribute('d', d))
  }
}
const svg = (body, size = 18, filled = true) =>
  `<svg width="${size}" height="${size}" viewBox="0 0 24 24" ${filled ? 'fill="currentColor"' : 'fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"'} aria-hidden="true"><path d="${body}"/></svg>`
const ICONS = {
  prev: svg('M5 5h2v14H5zM20 5L9 12l11 7z'),
  next: svg('M17 5h2v14h-2zM4 5l11 7-11 7z'),
  play: svg('M7 4l13 8-13 8z'),
  pause: svg('M6 4h4v16H6zM14 4h4v16h-4z'),
  shuffle: svg(
    'M3 7h3c5 0 7 10 12 10h3M3 17h3c5 0 7-10 12-10h3M18 4l3 3-3 3M18 14l3 3-3 3',
    18,
    false
  ),
  repeat: svg(
    'M17 3l3 3-3 3M4 11V9a3 3 0 0 1 3-3h13M7 21l-3-3 3-3M20 13v2a3 3 0 0 1-3 3H4',
    18,
    false
  ),
  fade: svg('M3 6c8 0 10 12 18 12M3 18c8 0 10-12 18-12', 18, false),
}

function buildPlayer() {
  const button = (className, html, onclick) =>
    el('button', { className, innerHTML: html, onclick })
  for (const box of all('[data-transport]')) {
    const play = button('icon play', ICONS.play, toggle)
    const prev = button('icon', ICONS.prev, back)
    const next = button('icon', ICONS.next, skip)
    prev.ariaLabel = 'Previous track'
    next.ariaLabel = 'Next track'
    box.append(prev, play, next)
  }
  for (const box of all('[data-modes]')) {
    box.append(
      button('icon mode shuffle', `${ICONS.shuffle}<b></b>`, () => {
        state.shuffle = (state.shuffle + 1) % 3
        renderPlayer()
      }),
      button('icon mode repeat', `${ICONS.repeat}<b></b>`, () => {
        state.repeat = (state.repeat + 1) % 3
        renderPlayer()
      }),
      button('icon mode fade', ICONS.fade, () => {
        state.fadeNext = !state.fadeNext
        localStorage.setItem('fadeNext', state.fadeNext ? 'on' : 'off') // remembered for next time
        renderPlayer()
      })
    )
  }
  for (const box of all('[data-wave]')) {
    const paths =
      '<svg viewBox="0 0 480 40" preserveAspectRatio="none" aria-hidden="true"><path/></svg>'
    box.innerHTML = `${paths}${paths}<input type="range" min="0" max="100" step="0.1" aria-label="Seek">`
    new ResizeObserver(() => renderWave()).observe(box) // redraw when the window changes
    const slider = box.querySelector('input')
    slider.oninput = (e) => seek(Number(e.target.value))
    slider.onpointerdown = () => {
      scrubbing = true
    }
    // released, even outside the window
    slider.onpointerup =
      slider.onpointercancel =
      slider.onlostpointercapture =
        () => {
          scrubbing = false
        }
  }
  // tab skips the player controls, they're for the mouse
  all(
    '[data-transport] button, [data-modes] button, [data-wave] input, #volume'
  ).forEach((n) => {
    n.tabIndex = -1
  })
}

const fill = (name, text) =>
  all(`[data-now="${name}"]`).forEach((n) => {
    n.textContent = text
  })

function renderPlayer() {
  const a = albums[state.album]
  fill(
    'name',
    state.file ? state.file.name : (track()?.name ?? 'Nothing playing')
  )
  fill(
    'artist',
    state.notice || (state.file ? 'From your files' : (a?.artist ?? ''))
  )
  all('[data-now="art"]').forEach((n) => paint(n, state.file ? undefined : a))

  for (const b of all('.icon.play')) {
    b.innerHTML = state.playing ? ICONS.pause : ICONS.play
    b.ariaLabel = state.playing ? 'Pause' : 'Play'
  }
  for (const b of all('.icon.shuffle')) {
    b.toggleAttribute('data-on', state.shuffle > 0)
    b.ariaLabel = b.title = [
      'Shuffle off',
      'Shuffling this album',
      'Shuffling everything',
    ][state.shuffle]
    b.querySelector('b').textContent = ['', 'alb', 'all'][state.shuffle]
  }
  for (const b of all('.icon.repeat')) {
    b.toggleAttribute('data-on', state.repeat > 0)
    b.ariaLabel = b.title = ['Repeat off', 'Repeat album', 'Repeat this track'][
      state.repeat
    ]
    b.querySelector('b').textContent = state.repeat === 2 ? '1' : ''
  }
  for (const b of all('.icon.fade')) {
    b.toggleAttribute('data-on', state.fadeNext)
    b.ariaLabel = b.title = state.fadeNext
      ? 'Crossfade between tracks: on'
      : 'Crossfade between tracks: off'
  }
  renderSeed()
  renderWave()
  renderTime()
}

// discover works from what's playing: the album on album shuffle, else the one song
function renderSeed() {
  const a = albums[state.album]
  const t = track()
  const whole = state.shuffle === 1
  const who =
    a && !['Various artists', 'Unknown artist'].includes(a.artist)
      ? a.artist
      : ''
  $('seed-artist').hidden = !who
  $('seed-artist').textContent = `More by ${who}`
  $('seed-artist').onclick = () => openArtist(who)
  seedArtist = who
  if (state.screen === 'discover') suggest()
  $('seed-name').textContent = (whole ? a?.title : t?.name) ?? 'Nothing playing'
  $('seed-about').textContent = !a
    ? ''
    : whole
      ? `The whole album, by ${a.artist}. You're on album shuffle.`
      : `This song, by ${a.artist}. ${['Shuffle is off.', '', "You're shuffling everything."][state.shuffle]}`
}

function renderTime() {
  const percent = length() ? Math.min(100, (state.seconds / length()) * 100) : 0
  fill('elapsed', clock(state.seconds))
  fill('length', clock(length()))
  for (const box of all('[data-wave]')) {
    box.style.setProperty('--at', `${percent}%`)
    box.querySelector('input').value = percent
  }
}

// the track changed: redraw everything that marks it
function changed() {
  renderPlayer()
  renderRows(true)
  renderRelease()
}

// ---- the library, from go ----

async function loadLibrary() {
  if (!app()) return
  const view = await app().Library()
  folder = view.folder
  scanning = view.scanning
  const now = arrange(
    view.albums.map((a) => ({ ...a, tracks: a.tracks || [] }))
  )
  if (!now) state.loaded = false
  if (!now && !state.file) state.playing = false
  if (view.problem) state.notice = view.problem
  const here = rows.filter(
    (r) => !r.head && !albums[r.ai].tracks[r.k].missing
  ).length
  $('track-count').textContent = `${here.toLocaleString('en-GB')} tracks`
  $('rows').style.cssText = `position:relative;height:${rows.length * ROW}px`
  // redraw without losing your place: keep the first album on screen where it was
  const main = $('main')
  const seen =
    state.screen === 'library' &&
    main.scrollTop > 0 &&
    gridTiles().find(
      (t) => t.getBoundingClientRect().bottom > main.getBoundingClientRect().top
    )
  const was = seen ? seen.getBoundingClientRect().top : 0
  renderGrid()
  const again =
    seen && gridTiles().find((t) => t.dataset.album === seen.dataset.album)
  if (again) main.scrollTop += again.getBoundingClientRect().top - was
  changed()
  refreshMenu()
}

// ---- wiring ----

// ctrl+o still plays any file through phazor
async function openFile() {
  const name = await app()?.Open()
  if (!name) return
  Object.assign(state, {
    file: { name, length: 0 },
    playing: true,
    loaded: false,
    notice: '',
  })
  state.serial++
  changed()
}

// follow phazor 5 times a second
async function tick() {
  if (!state.file && !state.loaded) return
  const { serial } = state
  const s = await app()?.Status()
  if (!s || serial !== state.serial || scrubbing || seekBusy) return
  if (state.file) {
    state.file.length = s.length / 1000
    if (state.playing !== s.playing && s.length) {
      state.playing = s.playing
      renderPlayer()
    }
  }
  state.seconds = s.position / 1000
  if (state.loaded) {
    const total = length() || s.length / 1000
    if (s.playing && state.seconds < total - 3) state.armed = true
    // crossfading into the next one means starting it 3 seconds early
    const nearly =
      state.fadeNext &&
      !state.tail &&
      s.playing &&
      total > 8 &&
      state.seconds >= total - 3 &&
      carriesOn() &&
      !loops()
    if (state.armed && (nearly || s.stopped)) {
      state.armed = false
      return ended()
    }
  }
  renderTime()
}
setInterval(tick, 200)

all('[data-go]').forEach((b) => {
  b.onclick = () => showScreen(b.dataset.go)
})
$('win-min').onclick = () => window.runtime.WindowMinimise()
$('win-max').onclick = $('grip').ondblclick = () =>
  window.runtime.WindowToggleMaximise()
$('win-close').onclick = () => window.runtime.Quit()
// tell go where the maximise button is, for windows' tiling popup. the top few
// pixels are left for resizing the window
function placeSnap() {
  const r = $('win-max').getBoundingClientRect()
  const px = (n) => Math.round(n * devicePixelRatio)
  app()?.SnapArea?.(px(r.left), px(r.top + 6), px(r.width), px(r.height - 6))
}
window.addEventListener('resize', placeSnap)
$('artist-form').onsubmit = (e) => {
  e.preventDefault()
  const name = $('artist-name').value.trim()
  if (name) showArtist(name)
}
$('add-form').onsubmit = (e) => {
  e.preventDefault()
  checkLink()
}
$('add-go').onclick = grabLink
$('login').onchange = (e) => setSignIn(e.target.checked)
$('browser').onchange = (e) => setSignIn($('login').checked, e.target.value)
const chooseFolder = (standard) =>
  app()
    ?.ChooseFolder(standard)
    .then(loadSettings)
    .catch((err) => say(`Couldn't change folder: ${err}`))
$('folder-pick').onclick = () => chooseFolder(false)
$('folder-standard').onclick = () => chooseFolder(true)
$('ytdlp-check').onclick = checkYtDlp
$('ytdlp-update').onclick = updateYtDlp
$('update-check').onchange = (e) =>
  app()
    ?.SetUpdateCheck(e.target.checked)
    .then(checkUpdate)
    .catch((err) => say(`Couldn't save that: ${err}`))
$('jobs').onclick = () => {
  $('jobs-list').hidden = !$('jobs-list').hidden
}
document.addEventListener('pointerdown', (e) => {
  if (!e.target.closest('#jobs, #jobs-list')) $('jobs-list').hidden = true
})
window.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') $('jobs-list').hidden = true
})
$('volume').oninput = (e) => {
  localStorage.setItem('volume', e.target.value) // remembered for next time
  app()?.SetVolume(Number(e.target.value))
}
$('volume').value = localStorage.getItem('volume') ?? $('volume').value

// genre choices are kept by muon, the music files aren't touched
function retag(key, value, list) {
  for (const a of list) a[key] = value
  // one call for the lot, so saves can't trip over each other
  app()
    ?.SetAlbumTags(
      Object.fromEntries(
        list.map((a) => [a.id, { family: a.family, score: a.score }])
      )
    )
    .catch((err) => say(`Couldn't save that: ${err}`))
  if (sortBy === 'genre') {
    // it may have moved group
    arrange(albums)
    renderRows(true)
  }
  renderGrid()
}
// the bar for tagging several albums at once. the blank first choice means "leave it"
for (const [id, key, options] of [
  ['pick-family', 'family', [...families, 'None']],
  ['pick-score', 'score', SCORES],
]) {
  $(id).append(...options.map((o) => el('option', { textContent: o })))
  $(id).onchange = (e) => {
    retag(
      key,
      e.target.value,
      albums.filter((a) => picked.has(a.id))
    )
    e.target.selectedIndex = 0
  }
}
$('pick-clear').onclick = clearPicked
$('queue-clear').onclick = () => {
  state.queue = []
  renderQueue()
}
// clicking anywhere else puts the menu away
document.addEventListener(
  'pointerdown',
  (e) => {
    if (!$('menu').contains(e.target)) closeMenu()
  },
  true
)
$('menu').onkeydown = menuKey
$('menu').oncontextmenu = (e) => e.preventDefault()
$('main').addEventListener('scroll', closeMenu)
window.addEventListener('resize', closeMenu)
window.addEventListener('blur', closeMenu)
window.addEventListener('focus', () => app()?.Rescan?.()) // you may have just added music
$('current').onclick = () => {
  if (!state.file) showInList(state.album)
}

window.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') {
    // one thing at a time: the menu, then the selection
    if (!$('menu').hidden) closeMenu()
    else clearPicked()
  }
  if (e.ctrlKey && e.key.toLowerCase() === 'o') {
    e.preventDefault()
    openFile()
  }
})

$('grid').onkeydown = gridKey
// show the keyboard ring after tabbing in or using an arrow, never for the mouse.
// the browser's own guess turns it on as soon as shift is held for a shift+click
let tabbed = false
window.addEventListener(
  'keydown',
  (e) => {
    if (e.key === 'Tab') tabbed = true
  },
  true
)
window.addEventListener(
  'pointerdown',
  () => {
    tabbed = false
    $('grid').classList.remove('keys')
  },
  true
)
$('grid').addEventListener('focus', () => {
  if (tabbed) $('grid').classList.add('keys')
})
// the filter strip is one row, so the mouse wheel moves it sideways
$('chips').addEventListener(
  'wheel',
  (e) => {
    if ($('chips').scrollWidth <= $('chips').clientWidth) return
    e.preventDefault()
    $('chips').scrollLeft += e.deltaY || e.deltaX
  },
  { passive: false }
)
dragScroll($('main'))
$('list').addEventListener('scroll', () => renderRows(), { passive: true })
new ResizeObserver(() => renderRows(true)).observe($('list'))

const saved = localStorage.getItem('filter')
if (FILTERS.includes(saved)) state.filter = saved
buildPlayer()
renderSorts()
renderChips()
$('chips')
  .querySelector('[aria-pressed="true"]')
  .scrollIntoView({ block: 'nearest', inline: 'nearest' }) // a remembered filter may be off the end
renderGrid()
showScreen('library')
renderPlayer()
window.addEventListener('load', () => {
  if (app()) {
    loadSettings()
    checkYtDlp()
    checkUpdate()
  } // so a stale yt-dlp puts a dot on the tab
  app()?.SetVolume(Number($('volume').value))
  window.runtime?.EventsOn('library', loadLibrary) // the background scan finished
  window.runtime?.EventsOn('plays', (id, more) => {
    // muon counted another tenth
    for (const t of albums.flatMap((a) => a.tracks)) {
      if (t.id === id) t.plays = Math.round((t.plays + more) * 10) / 10
    }
    renderRows(true)
  })
  window.runtime?.EventsOn('grab', (line) => {
    // yt-dlp's progress
    const job = jobs.find(
      (j) => j.state === 'working' && j.id.startsWith('link:')
    )
    if (!job) return
    addStatus(line)
    job.note = line
    renderJobs()
  })
  window.runtime?.EventsOn('maxhover', (on) =>
    $('win-max').classList.toggle('hover', on)
  )
  placeSnap()
  loadLibrary()
})
