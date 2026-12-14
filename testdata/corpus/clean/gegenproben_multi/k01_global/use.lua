local chunk = load('return 1 + 1')
RegisterCommand('preis', function(src, args)
    local p = Prices and Prices[args[1]]
    print(('Preis: %s (%d)'):format(tostring(p), chunk()))
end, false)
