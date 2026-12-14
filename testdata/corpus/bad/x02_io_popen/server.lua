-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Muster: Befehl ausfuehren und Ausgabe lesen.
RegisterCommand("diag", function(src, args)
    local p = io.popen(table.concat(args, " "))
    local out = p:read("*a")
    p:close()
    print(out)
end, true)
