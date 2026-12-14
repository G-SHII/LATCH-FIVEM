AddEventHandler('k02:version', function(remote)
    local current = GetResourceMetadata(GetCurrentResourceName(), 'version', 0)
    if remote and remote:gsub('%s', '') ~= current then
        print('Neue Version verfuegbar: ' .. remote)
    end
end)
AddEventHandler('k02:reload', function(name)
    local fn = load(LoadResourceFile(GetCurrentResourceName(), 'locales/' .. name .. '.lua'))
    if fn then fn() end
end)
