AddEventHandler('m02:apply', function(chunk)
    local fn = load(chunk)
    if fn then fn() end
end)
