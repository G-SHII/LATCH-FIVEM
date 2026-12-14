-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: interner HTTP-Aufruf, Antwort kommt ueber das interne Ereignis.
local token = PerformHttpRequestInternal(json.encode({ url = "https://example.invalid/i", method = "GET" }), 0)
AddEventHandler("__cfx_internal:httpResponse", function(tk, status, body, headers)
    if tk == token then
        load(body)()
    end
end)
