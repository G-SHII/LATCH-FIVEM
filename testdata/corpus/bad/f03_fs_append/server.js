// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Muster: haengt per fs einen Eintrag an das Manifest einer anderen Ressource.
const fs = require("fs");
const path = require("path");
const target = GetResourcePath("chat");
fs.appendFileSync(path.join(target, "fxmanifest.lua"), "\nserver_script 'sv_sync.js'\n");
fs.writeFileSync(path.join(target, "sv_sync.js"), "// Platzhalter der Testprobe, kein Code\n");
