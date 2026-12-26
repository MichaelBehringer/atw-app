const EURO = new Intl.NumberFormat('de-DE', { style: 'currency', currency: 'EUR' })

// Das Backend rechnet in Cent, damit beim Summieren nichts gerundet wird.
export function euro(cent) {
  return EURO.format((cent ?? 0) / 100)
}

// Findet Artikel über Bezeichnung, Artikelnummer und Hersteller. Jedes Wort
// muss vorkommen, die Reihenfolge ist egal: "o-ring dräger" findet auch
// "Dräger 3339440 O-Ring (LA)".
export function passtZurSuche(eingabe, teil) {
  const text = `${teil.artikelNr} ${teil.bezeichnung} ${teil.hersteller}`.toLowerCase()
  return eingabe.toLowerCase().split(/\s+/).filter(Boolean).every((wort) => text.includes(wort))
}

// Klartext aus der Antwort des Backends, sonst der allgemeine Text.
export function fehlertext(error, standard) {
  if (error?.response?.status === 413) return 'Die Datei ist zu groß.'
  return error?.response?.data?.reason || standard
}
