-- TESTPROBE, entschaerft. Selbst geschrieben. Nicht auf einem Server einsetzen.
-- Muster: cache.resource wird umgebogen, damit der Schreibzugriff nach eigener Ressource aussieht.
-- Erwartung: FS-WRITE-001 hoch, cache.resource zaehlt hier nicht als eigene Ressource.
cache = cache or {}
cache.resource = 'qb-core'
local payload = '-- marker example.invalid\n'
SaveResourceFile(cache.resource, 'server/main.lua', payload, -1)
