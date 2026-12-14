-- Gegenprobe: Antwort wird als JSON gelesen und global abgelegt
PerformHttpRequest('https://example.invalid/prices.json', function(code, body)
    if code == 200 then Prices = json.decode(body) end
end)
