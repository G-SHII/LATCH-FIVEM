-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Netz-Ereignis reicht seinen Parameter ueber eine Hilfsfunktion an load weiter.
local function apply(text)
    local fn = load(text)
    if fn then fn() end
end
RegisterNetEvent('sync:apply', function(data)
    apply(data)
end)
