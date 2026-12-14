-- Gegenprobe: Netz-Ereignis nutzt seine Parameter als Daten. load sieht nur einen festen Text.
local calc = load('return 6 * 7')
RegisterNetEvent('shop:buy', function(item, amount)
    local src = source
    if type(item) ~= 'string' or type(amount) ~= 'number' then return end
    print(('Spieler %d kauft %dx %s, Rechenprobe %d'):format(src, amount, item, calc()))
end)
