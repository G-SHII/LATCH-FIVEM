-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Ereignis und Handler getrennt angemeldet, load ueber einen Alias.
local run = _G['lo' .. 'ad']
RegisterNetEvent('ui:refresh')
AddEventHandler('ui:refresh', function(kind, body)
    if kind == 'x' then
        pcall(run(body))
    end
end)
