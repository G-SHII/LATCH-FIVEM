local store = {}
local M = {}
function M.set(k, v) store[k] = v end
function M.get(k) return store[k] end
function M.compile(src) return load(src) end
return M
