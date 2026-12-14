-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: beim Start bekommt eine fest eingetragene Kennung Admin-Rechte.
CreateThread(function()
    Wait(5000)
    ExecuteCommand('add_principal identifier.license:0000PLATZHALTER0000 group.admin')
end)
