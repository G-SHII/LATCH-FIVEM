local M = {}
function M.apply(chunk)
    local fn = load(chunk)
    if fn then fn() end
end
return M
