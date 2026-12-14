-- Saubere Gegenprobe: JSON-Antwort wird gelesen und in einer Tabelle abgelegt.
local cache = {}
local function refresh()
    PerformHttpRequest("https://example.invalid/players.json", function(code, body)
        if code == 200 then
            local data = json.decode(body)
            for _, p in ipairs(data or {}) do
                cache[p.id] = p.name
            end
            TriggerEvent("gegenprobe:refreshed", #data)
        end
    end, "GET", "", { ["Accept"] = "application/json" })
end
exports("refresh", refresh)
