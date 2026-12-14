// Saubere Gegenprobe: fs nur zum Lesen, und String-Methoden namens exec.
const fs = require("fs");
const text = fs.readFileSync("config.json", "utf8");
const m = /"version":\s*"([^"]+)"/.exec(text);
console.log(m ? m[1] : "?");
