-- Gegenprobe: Kennungen bleiben auf dem Server (Vergleich, Ausgabe). Der Request nach
-- aussen ist eine Versionsabfrage ohne Spielerdaten.
local allowed = { ['license:beispiel'] = true }
AddEventHandler('playerConnecting', function(name, setKick)
    for _, id in ipairs(GetPlayerIdentifiers(source)) do
        if allowed[id] then
            print(name .. ' steht auf der Liste')
            return
        end
    end
end)
PerformHttpRequest('https://example.invalid/version.txt', function(status, text)
    if status == 200 and text ~= '1.0.0' then
        print('Neue Version verfuegbar: ' .. text)
    end
end, 'GET')
