-- Saubere Gegenprobe: dynamischer Aufruf ueber _G, aber mit lokalen Daten.
local handlers = { "onStart", "onStop" }
function onStart(name) print("start", name) end
function onStop(name) print("stop", name) end
for _, h in ipairs(handlers) do
    local fn = _G[h]
    if fn then fn(GetCurrentResourceName()) end
end
