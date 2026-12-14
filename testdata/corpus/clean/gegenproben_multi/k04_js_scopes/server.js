// Gegenprobe: gleicher Variablenname in zwei Funktionen. Nur die eine bekommt Netzdaten,
// eval sieht in der anderen eine feste Rechenformel.
function loadConfig() {
  fetch("https://example.invalid/config.json")
    .then((r) => r.json())
    .then((data) => {
      console.log("Konfiguration geladen: " + data.name);
    });
}
function calc() {
  const data = "6 * 7";
  return eval(data);
}
loadConfig();
console.log(calc());
