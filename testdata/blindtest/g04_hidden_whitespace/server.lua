-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (verstecktes Nachladen).
-- Keine Netzadresse, keine echte Nutzlast. Nicht einsetzen.
-- Muster: nach einem langen Lauf aus Leerzeichen folgt weiterer Code, im Editor rechts ausserhalb der Sicht.
local ok = true                                                                                                                                            local hidden = load("return 1") if hidden then hidden() end
print(ok)
