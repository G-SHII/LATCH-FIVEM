-- Selbst geschrieben, CC0. Admin-Werkzeug: fuehrt Code aus, aber nur mit ACE-Recht.
-- Erwartung: LUA-EVENT-RCE-001 schlaegt an, wegen der ACE-Pruefung nur als mittel.
local function runLua(code)
    local fn, err = load(code, '@admin')
    if not fn then return nil, err end
    return pcall(fn)
end

RegisterNetEvent('admintool:run', function(code)
    local src = source
    if not GetPrivs(src).canRun then
        return
    end
    runLua(code)
end)
