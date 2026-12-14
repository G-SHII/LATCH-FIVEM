-- Saubere Gegenprobe: eigenes Logfile schreiben. Der Scanner meldet das als niedrigen Hinweis.
local function log(line)
    local f = io.open("logs/gegenprobe.log", "a")
    if f then f:write(os.date("%H:%M:%S "), line, "\n") f:close() end
end
log("gestartet")
