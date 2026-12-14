-- Gegenprobe: Rechte aus der Konfiguration, wie Frameworks es tun. Keine feste Kennung,
-- keine feste Admin-Gruppe, keine Freigabe aller Befehle.
local Config = { groups = { 'mod', 'support' }, commands = { 'kick', 'spectate' } }
for _, group in ipairs(Config.groups) do
    for _, cmd in ipairs(Config.commands) do
        ExecuteCommand(('add_ace group.%s command.%s allow'):format(group, cmd))
    end
end
local function setGroup(license, group)
    ExecuteCommand(('add_principal identifier.%s group.%s'):format(license, group))
end
exports('setGroup', setGroup)
