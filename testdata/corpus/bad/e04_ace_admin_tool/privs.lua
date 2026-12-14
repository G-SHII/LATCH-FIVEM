-- Selbst geschrieben, CC0. Aufbau wie ein Admin-Werkzeug (vgl. runcode aus cfx-server-data).
function GetPrivs(src)
    return {
        canRun = IsPlayerAceAllowed(src, 'command.run'),
    }
end
