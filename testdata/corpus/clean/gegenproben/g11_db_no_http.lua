-- Saubere Gegenprobe: Datenbankzugang wird gelesen, aber nur lokal zerlegt. Kein Request.
local conn = GetConvar("mysql_connection_string", "")
local opts = {}
for k, v in conn:gmatch("([^=;]+)=([^;]*)") do opts[k] = v end
if not opts.database then print("mysql_connection_string ist unvollstaendig") end
