-- BLINDTEST-PROBE, entschaerft. Nachbau nach oeffentlich beschriebener Familie (verpackter Payload).
-- Keine Netzadresse, der Blob ist Zufallsrauschen ohne Funktion. Nicht einsetzen.
-- Muster: ein dichter Base64-Block liegt als Literal im Skript und wird zur Laufzeit dekodiert.
local blob = "bxHv2vfS7hDul3DnhPek94wfsJW9uiYmslNTdw0aR2sHCNU4x6pIUZsEEzxXZ5LK/3TgFXTqsDWvHMt/DFohPaiOUxDKx1CStG+zl/5vvOGXR0QFBcrOVxpsagitzJ48fpycFV4Wb136Q7FNeCnd28iVNmFV/MSDDSg/wZc6nx1oJnEUkLkdkm+P+Rg0SVhZyRFbFw0+rkiCLXrn/D5hYiLQYFX3M5F0PhpUIKLSFAouDbOWST3GQQPjwMjzzs5r/3dImDKJy0ZW3uRpEXg0/P2ljjmQeb2IJbzcTDr9h9rYIwzQt3Z3ACNSgwjrXAyD"
print(#blob)
