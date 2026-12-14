-- Saubere Gegenprobe: harmlose Convars zusammen mit einem Webhook.
local hostname = GetConvar("sv_hostname", "Server")
local maxClients = GetConvarInt("sv_maxclients", 32)
PerformHttpRequest("https://example.invalid/hook", function() end, "POST",
    json.encode({ content = ("%s gestartet (%d Slots)"):format(hostname, maxClients) }),
    { ["Content-Type"] = "application/json" })
