package models

// Preise laufen durchgehend in Cent, damit beim Summieren keine
// Rundungsfehler entstehen.

type Ersatzteil struct {
	TeilNo      int    `json:"teilNo"`
	ArtikelNr   string `json:"artikelNr"`
	Hersteller  string `json:"hersteller"`
	Bezeichnung string `json:"bezeichnung"`
	PE          string `json:"pe"`
	PreisCent   int64  `json:"preisCent"`
	// JJJJ-MM-TT, leer wenn in der Excel kein Datum steht.
	PreisDatum string `json:"preisDatum"`
	Aktiv      bool   `json:"aktiv"`
}

type ErsatzteilVerbrauch struct {
	VerbrauchNo int    `json:"verbrauchNo"`
	TeilNo      int    `json:"teilNo"`
	ArtikelNr   string `json:"artikelNr"`
	Hersteller  string `json:"hersteller"`
	Bezeichnung string `json:"bezeichnung"`
	PreisCent   int64  `json:"preisCent"`
	CityNo      int    `json:"cityNo"`
	City        string `json:"city"`
	PersNo      int    `json:"persNo"`
	Name        string `json:"name"`
	// JJJJ-MM-TT
	DateWork string `json:"dateWork"`
	Anzahl   int    `json:"anzahl"`
}

type ErsatzteilPosition struct {
	TeilNo int `json:"teilNo"`
	Anzahl int `json:"anzahl"`
}

type ErsatzteilVerbrauchNeu struct {
	City       int                  `json:"city"`
	User       int                  `json:"user"`
	DateWork   string               `json:"dateWork"`
	Positionen []ErsatzteilPosition `json:"positionen"`
}

type ErsatzteilVerbrauchUpdate struct {
	VerbrauchNo int    `json:"verbrauchNo"`
	City        int    `json:"city"`
	DateWork    string `json:"dateWork"`
	Anzahl      int    `json:"anzahl"`
}

type ErsatzteilAenderung struct {
	ArtikelNr    string `json:"artikelNr"`
	Bezeichnung  string `json:"bezeichnung"`
	PreisAltCent int64  `json:"preisAltCent"`
	PreisNeuCent int64  `json:"preisNeuCent"`
}

type ErsatzteilImportFehler struct {
	Zeile int    `json:"zeile"`
	Grund string `json:"grund"`
}

// ErsatzteilImportErgebnis beschreibt, was ein Upload bewirkt - als Vorschau
// oder als Ergebnis der Uebernahme.
type ErsatzteilImportErgebnis struct {
	Neu          []Ersatzteil             `json:"neu"`
	Geaendert    []ErsatzteilAenderung    `json:"geaendert"`
	Reaktiviert  []Ersatzteil             `json:"reaktiviert"`
	Entfallen    []Ersatzteil             `json:"entfallen"`
	Unveraendert int                      `json:"unveraendert"`
	Fehler       []ErsatzteilImportFehler `json:"fehler"`
}
