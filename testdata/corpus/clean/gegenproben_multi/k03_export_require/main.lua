-- Gegenprobe: Export und Modul bekommen die Antwort, fuehren sie aber nicht aus
local cache = require 'modules.cache'
exports('getMotd', function() return cache.get('motd') end)
PerformHttpRequest('https://example.invalid/motd.txt', function(code, body)
    cache.set('motd', body)
    exports[GetCurrentResourceName()]:getMotd()
end)
