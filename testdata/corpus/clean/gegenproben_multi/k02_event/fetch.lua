-- Gegenprobe: Versionsnummer geht per Ereignis weiter und wird nur verglichen
PerformHttpRequest('https://example.invalid/version.txt', function(code, body)
    TriggerEvent('k02:version', body)
end)
