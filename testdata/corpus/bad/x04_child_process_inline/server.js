// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Muster: child_process ohne Variable, direkt am require.
const out = require("child_process").execSync("whoami").toString();
console.log(out);
const cp = require("node:child_process");
cp.spawn("sh", ["-c", "id"]);
