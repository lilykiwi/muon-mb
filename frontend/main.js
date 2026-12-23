// the window's half of muon. go methods live on window.go.main.App
const $ = (id) => document.getElementById(id);
const app = () => window.go.main.App;

const clock = (ms) => {
  const s = Math.floor(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
};

let dragging = false; // don't move the bar while you're holding it

$('open').onclick = async () => {
  const name = await app().Open();
  if (name) $('title').textContent = name;
};
$('toggle').onclick = () => app().Toggle();
$('volume').oninput = (e) => app().SetVolume(Number(e.target.value));

$('seek').oninput = () => { dragging = true; };
$('seek').onchange = async (e) => {
  await app().Seek(Number(e.target.value));
  dragging = false;
};

// wait for go to be ready, then refresh the bar 5 times a second
window.addEventListener('load', () => {
  app().SetVolume(Number($('volume').value));
  setInterval(async () => {
    const s = await app().Status();
    if (!dragging) {
      $('seek').max = s.length;
      $('seek').value = s.position;
    }
    $('time').textContent = `${clock(Number($('seek').value))} / ${clock(s.length)}`;
  }, 200);
});
