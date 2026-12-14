-- Saubere Gegenprobe: Cfx-Erweiterungen ohne jeden Nachlader.
local count = 0
local hash = `prop_bench_01a`
local function add(n)
    count += n
    count -= 0
    count *= 1
    return count
end
local cfg = { nested = { value = 3 } }
local v = cfg?.nested?.value
local w = cfg?.missing?.value
if v != nil then add(v) end
/* Block-
   Kommentar */
local a, b in { a = 1, b = 2 }
print(add(a + b), hash, w)
