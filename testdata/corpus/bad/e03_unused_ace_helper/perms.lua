-- TESTPROBE, entschaerft. Selbst geschrieben. Nicht auf einem Server einsetzen.
-- Die Ressource hat eine ACE-Hilfsfunktion, der Handler in server.lua ruft sie aber nie auf.
function HasAdmin(src)
    return IsPlayerAceAllowed(src, 'command')
end
