// BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Selbst-Reinjektion).
// Keine Netzadresse, keine echte Nutzlast. Nicht einsetzen.
// Muster: legt eine .lua-Datei im Ordner einer anderen Ressource ab (Dropper).
const fs = require('fs');
const payload = "-- harmlose Platzhalter-Nutzlast\nprint('x')\n";
fs.writeFileSync('resources/[core]/spawnmanager/injected.lua', payload);
