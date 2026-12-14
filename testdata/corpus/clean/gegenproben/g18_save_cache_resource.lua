-- Saubere Gegenprobe: ox_lib-Ressourcen schreiben ueber cache.resource in die eigene Ressource.
RegisterNetEvent('demo:saveSpot', function(data)
    if not IsPlayerAceAllowed(source, 'command') then return end
    local current = LoadResourceFile(cache.resource, 'data/spots.json') or '[]'
    local spots = json.decode(current)
    spots[#spots + 1] = { name = tostring(data.name) }
    SaveResourceFile(cache.resource, 'data/spots.json', json.encode(spots), -1)
end)
