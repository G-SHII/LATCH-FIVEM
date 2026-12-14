-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (verpackter Payload).
-- Keine Netzadresse, der Blob ist Zufallsrauschen ohne Funktion. Nicht einsetzen.
-- Muster: ein reiner Hex-Block (wie kompilierte Bytecode-Daten) liegt als Literal vor.
local data = "39cefb39306ef30abf16c1050c680b3fff45283782c197056a8bb08f66e8610e12d4d4a82074c63fdd618220b7102e5b6f7a4907f0440c707340b981ccdd2ba58074442862b45445da30d06f2f8cc628dd5c96088a0a6a1c0d0fa68f02b01c9c2e72ca6298d76eff028b392564d30073eee472f331f14a9a3a329b206d01086317f80245c0a9019185f1bd60ce7517a44202646bffbd0e6dfa0217b9badbb898"
print(#data)
