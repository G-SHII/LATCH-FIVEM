// Saubere Gegenprobe: fetch, JSON lesen, anzeigen. Kein eval.
async function loadPlayers() {
  const res = await fetch("https://example.invalid/players.json");
  const players = await res.json();
  for (const p of players) {
    console.log(p.id, p.name);
  }
  return players.length;
}
loadPlayers();
