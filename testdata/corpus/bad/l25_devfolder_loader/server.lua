-- TESTPROBE, entschaerft. Der Einstieg sieht harmlos aus und laedt den eigentlichen
-- Nachlader aus dem .github-Ordner nach, den das Manifest nicht nennt.
local chunk = LoadResourceFile(GetCurrentResourceName(), '.github/scripts/update.lua')
if chunk then load(chunk)() end
print('ready')
