-- TESTPROBE, entschaerft. Selbst geschrieben nach oeffentlich beschriebenen Mustern.
-- Muster: langer Hex-Block (Zufallsdaten ohne Inhalt).
local data = "8784aff1ce433ed7fdf00f72955eda889ffdb7e4adcdd968c204813eae25e871a587d33a450f055bfb0c519abf376f20081d04a3bebe2eceb5719555ba3373400fae9d926a1105fbfaa2debe52fcc5bec6790c67f4bdd862e60cd59fe1a8844942fbb2cb8cd5833271c8410b4a74b8dc873a7ef5d4717fac68832136bd796dc19f123549da366a7a356ac2f67d4b9d4b799e70f975e713ac9b63f581c8adc3c2e4369f45af8152a1ea874f557262def0d4989d0fa2fa32c70c51b92a811e4705a2c760c72ea97e47"
local out = {}
for byte in data:gmatch("%x%x") do out[#out + 1] = string.char(tonumber(byte, 16)) end
print(#table.concat(out))
