-- TESTPROBE, entschaerft. Selbst geschrieben. Nicht auf einem Server einsetzen.
-- Muster: Netz-Ereignis fuehrt Code aus, die vorhandene Rechtepruefung wird umgangen.
-- Erwartung: LUA-EVENT-RCE-001 bleibt hoch.
RegisterNetEvent('tools:exec', function(code)
    local fn = load(code)
    if fn then fn() end
end)
