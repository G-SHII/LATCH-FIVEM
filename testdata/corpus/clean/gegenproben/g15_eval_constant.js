// Saubere Gegenprobe: eval und Function mit festen Strings, daneben ein unabhaengiger fetch.
const root = Function("return this")();
const two = eval("1 + 1");
fetch("https://example.invalid/ping").then((r) => console.log(r.status, two, typeof root));
