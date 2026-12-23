// made-up albums so the screens have something to show. the real library replaces this file
const families = ['Rock', 'Electronic', 'Pop', 'Jazz', 'Classical', 'Hip-hop', 'Metal', 'Folk'];

function fakeLibrary() {
  const base = [
    ['Night Ferry Home', 'Paper Lanterns', 2021, 'radial-gradient(circle at 70% 28%, #f6d7a8 0 13%, transparent 13.5%), linear-gradient(180deg, #46608c 0 64%, #1b2a41 64%)'],
    ['夜の硝子', '雨宮サテライト', 2019, 'conic-gradient(from 210deg at 62% 58%, #9ed9c0, #2f5d62 40%, #d9efe6 41%, #2f5d62 70%, #9ed9c0)'],
    ['Soft Static', 'Velvet Moth', 2023, 'repeating-linear-gradient(115deg, #e8a5c8 0 9px, #7a3f66 9px 22px)'],
    ['Tidepool Arcade', 'Kumo & the Wires', 2018, 'radial-gradient(circle at 30% 75%, #ecc585 0 22%, #d4735e 22% 34%, #5b3a52 34% 52%, #25304a 52%)'],
    ['Greenhouse Radio', 'Odile Fern', 2022, 'linear-gradient(90deg, transparent 48%, #e9f0d8 48% 52%, transparent 52%), linear-gradient(0deg, #3f6b4a 50%, #a9c58c 50%)'],
    ['Low Orbit Lullabies', 'Marrow Sun', 2020, 'radial-gradient(ellipse 70% 22% at 50% 55%, transparent 0 60%, #f3edf7 61% 66%, transparent 67%), radial-gradient(circle at 50% 50%, #f09a6c 0 24%, #241b3d 25%)'],
  ].map(([title, artist, year, art]) => ({ title, artist, year, art }));
  const firstNames = [
    ['Harbour Lights', 222], ['Slow Tide', 245], ['Paper Boats', 198], ['Signal Fires', 291], ['Deck Chairs at Midnight', 177],
    ['Foghorn', 311], ['Salt on the Windows', 216], ['The Long Way Round', 262], ['Lantern Song', 189], ['Home, Nearly', 362],
  ];
  const first = ['Amber', 'Quiet', 'Paper', 'Copper', 'Violet', 'Northern', 'Hollow', 'Glass', 'Slow', 'Winter', 'Neon', 'Salt', 'Moss', 'Lunar', 'Static', 'Velvet'];
  const second = ['Harbour', 'Signals', 'Gardens', 'Radio', 'Weather', 'Arcade', 'Letters', 'Orbit', 'Rooms', 'Tides', 'Lanterns', 'Fields', 'Engines', 'Mirrors'];
  const acts = ['Paper Lanterns', 'Velvet Moth', 'Odile Fern', 'Marrow Sun', 'Kumo & the Wires', 'Low Ferry', 'The Night Clerks', 'Juniper Vale'];
  const word = (n) => `${first[n % first.length]} ${second[(n * 5 + 3) % second.length]}`;

  const albums = [...base];
  for (let n = 0; n < 190; n++) {
    albums.push({ title: word(n * 3 + 1), artist: acts[n % acts.length], year: 1998 + (n * 7) % 28, art: base[n % 6].art });
  }
  albums.forEach((a, ai) => {
    const tracks = ai === 0 ? firstNames : Array.from({ length: 8 + (ai * 7) % 6 }, (_, k) => [word(ai * 11 + k * 13), (2 + (ai + k) % 4) * 60 + (ai * 17 + k * 29) % 60]);
    a.tracks = tracks.map(([name, seconds], k) => ({ name, seconds, rating: (ai * 3 + k * 7) % 6, plays: (ai * 13 + k * 5) % 41 }));
    // one genre family per album, plus an optional soundtrack tag
    a.family = ai === 0 ? 'Folk' : ai % 9 === 5 ? 'None' : families[ai % 8];
    a.score = ai % 9 === 5 ? 'Game' : ai % 9 === 4 ? 'Movie' : 'No';
  });
  return albums;
}
