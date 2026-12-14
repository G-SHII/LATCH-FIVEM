-- Saubere Gegenprobe: Versionspruefung per HTTP, Antwort wird nur verglichen und ausgegeben.
local current = GetResourceMetadata(GetCurrentResourceName(), "version", 0)
PerformHttpRequest("https://example.invalid/version.txt", function(status, body)
    if status ~= 200 or not body then return end
    local latest = body:match("%d+%.%d+%.%d+")
    if latest and latest ~= current then
        print(("Neue Version verfuegbar: %s (installiert: %s)"):format(latest, current))
    end
end, "GET")
