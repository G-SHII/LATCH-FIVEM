-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Muster: Code als Dezimal-Escapes, typisch fuer Lua-Obfuskatoren. Der Inhalt ist ein harmloses print.
local s = "\112\114\105\110\116\40\34\84\101\115\116\112\114\111\98\101\32\111\104\110\101\32\83\99\104\97\100\102\117\110\107\116\105\111\110\44\32\110\117\114\32\97\108\115\32\69\115\99\97\112\101\45\70\111\108\103\101\32\103\101\115\99\104\114\105\101\98\101\110\44\32\100\97\109\105\116\32\100\101\114\32\68\101\116\101\107\116\111\114\32\101\116\119\97\115\32\102\105\110\100\101\116\34\41"
local f = load(s)
if f then f() end
