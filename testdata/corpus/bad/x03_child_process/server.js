// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Muster: child_process.exec mit einem Befehl aus einem Ereignis.
const { exec } = require("child_process");
onNet("diag:run", (cmd) => {
  exec(cmd, (err, stdout) => {
    console.log(stdout);
  });
});
