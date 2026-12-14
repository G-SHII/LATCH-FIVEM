-- Saubere Gegenprobe: HTTP und load in derselben Datei, aber ohne Verbindung.
local settings = load(LoadResourceFile(GetCurrentResourceName(), "settings.lua") or "return {}")()

local function log(message)
    PerformHttpRequest(settings.webhook or "https://example.invalid/hook", function(code)
        if code >= 400 then print("Log fehlgeschlagen: " .. code) end
    end, "POST", json.encode({ content = message }), { ["Content-Type"] = "application/json" })
end

AddEventHandler("playerDropped", function(reason) log("Spieler weg: " .. reason) end)
