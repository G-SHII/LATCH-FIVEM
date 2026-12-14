-- Probe: die Senke ist ein Export der eigenen Ressource
exports('apply', function(chunk)
    local fn = load(chunk)
    if fn then fn() end
end)
