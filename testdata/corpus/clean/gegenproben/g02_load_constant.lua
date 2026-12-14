-- Saubere Gegenprobe: load mit festem String, kein Netz.
local calc = load("return 1 + 1")
print(calc())
local fmt = load("local a, b = ... return a .. b")
print(fmt("x", "y"))
