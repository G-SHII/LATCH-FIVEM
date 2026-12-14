-- Saubere Gegenprobe: langer Fliesstext und eine lange SQL-Abfrage sind keine Datenbloecke.
local help = "Dieser Befehl zeigt die Liste aller Fahrzeuge, die dir gehoeren, zusammen mit dem Kennzeichen, dem Standort der Garage und dem Zustand von Motor und Karosserie. Mit dem Zusatz 'alle' siehst du auch Fahrzeuge, die gerade nicht in einer Garage stehen. Fuer Admins gibt es den Zusatz 'spieler', gefolgt von der ID."
local query = [[SELECT owner, plate, garage, engine, body, fuel, stored FROM owned_vehicles WHERE owner = ? AND stored = 1 AND garage IS NOT NULL AND plate NOT IN (SELECT plate FROM impounded_vehicles WHERE released = 0) ORDER BY garage ASC, plate ASC LIMIT 100]]
print(#help, #query)
