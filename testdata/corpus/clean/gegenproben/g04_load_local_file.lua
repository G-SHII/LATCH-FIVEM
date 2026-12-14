-- Saubere Gegenprobe: Modul-Lader, der eine Datei der eigenen Ressource laedt.
local function loadModule(name)
    local path = ("modules/%s.lua"):format(name)
    local source = LoadResourceFile(GetCurrentResourceName(), path)
    if not source then error("Modul fehlt: " .. path) end
    local chunk, err = load(source, "@" .. path)
    if not chunk then error(err) end
    return chunk()
end
return loadModule
