-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Selbst-Reinjektion).
-- Keine Netzadresse, keine echte Nutzlast. Nicht einsetzen.
-- Muster: schreibt per SaveResourceFile eine Skriptdatei in eine FREMDE Ressource.
local payload = "-- harmlose Platzhalter-Nutzlast\nprint('x')\n"
SaveResourceFile('spawnmanager', 'hook.lua', payload, -1)
