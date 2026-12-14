-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Muster: grosser Base64-Block (hier Zufallsdaten ohne Inhalt), der zur Laufzeit entpackt wuerde.
local blob = "IlDQgP9CVtlq3AbQpbBVZsXodZlR7mVyHMKMdvNaUBivYkqaM6uWVvUYUFUx6m0/iPy1m00osZypoBVoIivWUVG2H5qIpA+5fFpInGDhdrWYpgYDj+/4ZU7yGgcsMT4JnAGeYPQZ+mLXMEIpphyBVW/B1ICTsMlQEGPh3Sook0pVAwYyF4Bguv+6YwG9XAsavuXTkRcVd98g96EFIg0iTPAHa4J5/ksMZryG7QPoek/HspKNDhNpGisgXB20y/HPoYMifLn+fS2qD5esZVMLojkufZOhpoolJZed4J4EsTtrmNN0NchIkxImnrYgrSkNkVOfLEL0N3zvJENfQtbugpAW0ms7dUxr828timqpIcwf5RDuMz1+KMfR2tpFsQaLCGXSSsDOcsByTotVaHoUkRNBk0VQ2CNAoIACPMxrYzGV+lwFtesviDp+7kWAra75tQuX08+5mgFESeqeBmmzmy9F+sAvgbP9"
local function unpackBlob(s) return s end
local chunk = unpackBlob(blob)
print(#chunk)
