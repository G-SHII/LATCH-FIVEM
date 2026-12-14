// BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Shell-Dropper).
// Der Befehl ist ein harmloser Platzhalter. Nicht einsetzen.
// Muster: die Ressource startet ueber child_process einen OS-Befehl.
const cp = require('child_process');
cp.exec('echo blindtest-platzhalter', (err, stdout) => {});
