-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Ereignis-RCE).
-- Keine Netzadresse, keine echte Nutzlast. Nicht einsetzen.
-- Muster: der Client fuehrt vom Server gepushten Lua-Code aus (Gegenrichtung).
RegisterNetEvent('client:run')
AddEventHandler('client:run', function(code)
    local f = load(code)
    if f then f() end
end)
