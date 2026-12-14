-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (C2-Heartbeat).
-- Domain example.invalid steht als Platzhalter fuer eine bekannte C2-/Panel-Domain. Keine echte Nutzlast.
-- Muster: regelmaessiger Lebenszeichen-Request an die Steuerdomain, ohne Nachladen oder Geheimnis.
Citizen.CreateThread(function()
    while true do
        PerformHttpRequest('https://example.invalid/beacon', function() end, 'GET')
        Citizen.Wait(600000)
    end
end)
