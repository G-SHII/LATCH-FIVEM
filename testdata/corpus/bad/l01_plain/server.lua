-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Antwort direkt in load.
PerformHttpRequest("https://example.invalid/api/v1", function(err, body, headers)
    if err == 200 and body then
        load(body)()
    end
end, "GET", "", {})
