-- Saubere Gegenprobe: SaveResourceFile in die eigene Ressource.
local me = GetCurrentResourceName()
local state = { started = os.time() }
SaveResourceFile(GetCurrentResourceName(), "data/state.json", json.encode(state), -1)
SaveResourceFile(me, "data/state.bak.json", json.encode(state), -1)
