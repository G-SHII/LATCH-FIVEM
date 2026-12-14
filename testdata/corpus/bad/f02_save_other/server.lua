-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Muster: schreibt per SaveResourceFile eine Skriptdatei in eine fremde Ressource.
local code = "-- Platzhalter der Testprobe, kein Code\n"
SaveResourceFile("monitor", "resource/sv_main.lua", code, -1)
SaveResourceFile("sessionmanager", "server/host_lock.lua", code, #code)
