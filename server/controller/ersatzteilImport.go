package controller

import (
	"database/sql"
	. "ffAPI/models"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

const ersatzteilBlatt = "Preise"

// Die Spalten A bis F in fester Reihenfolge. Verglichen wird nur der Anfang,
// weil in E zusaetzlich "ohne MwSt" steht.
var ersatzteilKopf = []string{"hersteller", "artikel-nr", "artikelbezeichnung", "pe", "einzelpreis", "datum"}

// EingabeFehler ist ein Fehler, den der Nutzer selbst beheben kann. Der Text
// wird ihm angezeigt - technische Fehler dagegen landen nur im Log.
type EingabeFehler struct{ Grund string }

func (e EingabeFehler) Error() string { return e.Grund }

type excelInhalt struct {
	Teile  []Ersatzteil
	Fehler []ErsatzteilImportFehler
	// Alle Artikelnummern der Datei, auch die aus fehlerhaften Zeilen. Ein
	// Tippfehler beim Preis soll den Artikel nicht ausblenden.
	Vorhanden map[string]bool
}

// artikelSchluessel vergleicht so wie die Datenbank: ohne Gross-/Kleinschreibung.
func artikelSchluessel(nr string) string {
	return strings.ToUpper(strings.TrimSpace(nr))
}

func einzeilig(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func liesErsatzteilExcel(r io.Reader) (excelInhalt, error) {
	inhalt := excelInhalt{Vorhanden: map[string]bool{}}

	// Limit gegen Dateien, die sich beim Entpacken aufblaehen.
	const limit = 100 << 20
	f, openErr := excelize.OpenReader(r, excelize.Options{UnzipSizeLimit: limit, UnzipXMLSizeLimit: limit})
	if openErr != nil {
		return inhalt, EingabeFehler{"Die Datei ist keine lesbare Excel-Datei (.xlsx)."}
	}
	defer f.Close()

	blatt := ""
	for _, name := range f.GetSheetList() {
		if strings.EqualFold(strings.TrimSpace(name), ersatzteilBlatt) {
			blatt = name
		}
	}
	if blatt == "" {
		return inhalt, EingabeFehler{"Das Tabellenblatt \"" + ersatzteilBlatt + "\" fehlt."}
	}

	// Rohwerte, sonst kaeme das Anzeigeformat zurueck - ein Preis etwa als
	// "20,64 €" oder ein Datum als "24.10.25".
	zeilen, readErr := f.GetRows(blatt, excelize.Options{RawCellValue: true})
	if readErr != nil {
		return inhalt, EingabeFehler{"Das Tabellenblatt \"" + ersatzteilBlatt + "\" ist nicht lesbar."}
	}
	if len(zeilen) == 0 {
		return inhalt, EingabeFehler{"Das Tabellenblatt \"" + ersatzteilBlatt + "\" ist leer."}
	}
	for i, erwartet := range ersatzteilKopf {
		if !strings.HasPrefix(strings.ToLower(einzeilig(zelle(zeilen[0], i))), erwartet) {
			spalte, _ := excelize.ColumnNumberToName(i + 1)
			return inhalt, EingabeFehler{fmt.Sprintf("Unerwarteter Aufbau: Spalte %s heißt \"%s\", erwartet wird \"%s\".", spalte, einzeilig(zelle(zeilen[0], i)), erwartet)}
		}
	}

	props, propsErr := f.GetWorkbookProps()
	mit1904 := propsErr == nil && props.Date1904 != nil && *props.Date1904

	for i, zeile := range zeilen[1:] {
		nr := i + 2
		leer := true
		for s := range ersatzteilKopf {
			leer = leer && zelle(zeile, s) == ""
		}
		if leer {
			continue
		}

		teil := Ersatzteil{
			Hersteller:  einzeilig(zelle(zeile, 0)),
			ArtikelNr:   einzeilig(zelle(zeile, 1)),
			Bezeichnung: einzeilig(zelle(zeile, 2)),
			PE:          zahlOhneExponent(zelle(zeile, 3)),
			Aktiv:       true,
		}
		// Nur echte Zahlenzellen umwandeln (1.0020783E7 -> 10020783). Bei
		// Textzellen koennte eine Nummer wie "00123" oder "12E3" sonst
		// verfaelscht werden.
		typ, _ := f.GetCellType(blatt, "B"+strconv.Itoa(nr))
		if typ == excelize.CellTypeUnset || typ == excelize.CellTypeNumber {
			teil.ArtikelNr = zahlOhneExponent(teil.ArtikelNr)
		}

		melde := func(grund string) {
			inhalt.Fehler = append(inhalt.Fehler, ErsatzteilImportFehler{Zeile: nr, Grund: grund})
		}

		if teil.ArtikelNr == "" {
			melde("Artikelnummer fehlt")
			continue
		}
		schluessel := artikelSchluessel(teil.ArtikelNr)
		if inhalt.Vorhanden[schluessel] {
			melde("Artikelnummer " + teil.ArtikelNr + " kommt mehrfach vor, es gilt die erste Zeile")
			continue
		}
		inhalt.Vorhanden[schluessel] = true

		if teil.Bezeichnung == "" {
			melde("Bezeichnung fehlt (" + teil.ArtikelNr + ")")
			continue
		}
		cent, ok := preisInCent(zelle(zeile, 4))
		if !ok {
			melde("Kein gültiger Preis (" + teil.ArtikelNr + ")")
			continue
		}
		teil.PreisCent = cent
		if utf8.RuneCountInString(teil.ArtikelNr) > 50 || utf8.RuneCountInString(teil.Hersteller) > 100 || utf8.RuneCountInString(teil.Bezeichnung) > 500 || utf8.RuneCountInString(teil.PE) > 20 {
			melde("Text zu lang (" + teil.ArtikelNr + ")")
			continue
		}
		teil.PreisDatum = excelDatum(zelle(zeile, 5), mit1904)

		inhalt.Teile = append(inhalt.Teile, teil)
	}

	if len(inhalt.Teile) == 0 {
		return inhalt, EingabeFehler{"Die Datei enthält keine gültigen Artikel."}
	}
	return inhalt, nil
}

func zelle(zeile []string, i int) string {
	if i >= len(zeile) {
		return ""
	}
	return strings.TrimSpace(zeile[i])
}

// zahlOhneExponent macht aus "1.0020783E7" oder "5.0" eine lesbare Zahl. Was
// keine Zahl ist, bleibt unveraendert.
func zahlOhneExponent(wert string) string {
	zahl, parseErr := strconv.ParseFloat(wert, 64)
	if parseErr != nil || math.IsNaN(zahl) || math.IsInf(zahl, 0) {
		return wert
	}
	return strconv.FormatFloat(zahl, 'f', -1, 64)
}

func preisInCent(wert string) (int64, bool) {
	wert = strings.TrimSpace(strings.ReplaceAll(wert, "€", ""))
	// Als Text eingetragene Preise in deutscher Schreibweise: 1.234,50
	if strings.Contains(wert, ",") {
		wert = strings.ReplaceAll(strings.ReplaceAll(wert, ".", ""), ",", ".")
	}
	preis, parseErr := strconv.ParseFloat(wert, 64)
	if parseErr != nil || math.IsNaN(preis) || preis <= 0 || preis >= 1e8 {
		return 0, false
	}
	cent := int64(math.Round(preis * 100))
	return cent, cent > 0
}

// excelDatum liefert JJJJ-MM-TT. Das Datum ist nur eine Information; ein
// unlesbares wird deshalb leer uebernommen und nicht als Fehler gemeldet.
func excelDatum(wert string, mit1904 bool) string {
	if seriell, parseErr := strconv.ParseFloat(wert, 64); parseErr == nil && seriell >= 1 && seriell < 2958466 {
		if datum, datumErr := excelize.ExcelDateToTime(seriell, mit1904); datumErr == nil {
			return datum.Format(time.DateOnly)
		}
		return ""
	}
	for _, format := range []string{"02.01.2006", "2.1.2006", "02.01.06", time.DateOnly} {
		if datum, parseErr := time.Parse(format, wert); parseErr == nil {
			return datum.Format(time.DateOnly)
		}
	}
	return ""
}

type ersatzteilUpdate struct {
	TeilNo int
	Teil   Ersatzteil
}

// vergleicheErsatzteile stellt Datei und Bestand gegenueber. updates sind die
// zu schreibenden Zeilen (geaendert oder wieder aktiv).
func vergleicheErsatzteile(inhalt excelInhalt, bestand []Ersatzteil) (ErsatzteilImportErgebnis, []ersatzteilUpdate) {
	ergebnis := ErsatzteilImportErgebnis{
		Neu: []Ersatzteil{}, Geaendert: []ErsatzteilAenderung{}, Reaktiviert: []Ersatzteil{},
		Entfallen: []Ersatzteil{}, Fehler: []ErsatzteilImportFehler{},
	}
	ergebnis.Fehler = append(ergebnis.Fehler, inhalt.Fehler...)
	updates := []ersatzteilUpdate{}

	nachNummer := map[string]Ersatzteil{}
	for _, alt := range bestand {
		nachNummer[artikelSchluessel(alt.ArtikelNr)] = alt
	}

	for _, neu := range inhalt.Teile {
		alt, bekannt := nachNummer[artikelSchluessel(neu.ArtikelNr)]
		if !bekannt {
			ergebnis.Neu = append(ergebnis.Neu, neu)
			continue
		}
		neu.TeilNo = alt.TeilNo
		switch {
		case neu == alt:
			ergebnis.Unveraendert++
			continue
		case !alt.Aktiv:
			ergebnis.Reaktiviert = append(ergebnis.Reaktiviert, neu)
		default:
			ergebnis.Geaendert = append(ergebnis.Geaendert, ErsatzteilAenderung{
				ArtikelNr: neu.ArtikelNr, Bezeichnung: neu.Bezeichnung,
				PreisAltCent: alt.PreisCent, PreisNeuCent: neu.PreisCent,
			})
		}
		updates = append(updates, ersatzteilUpdate{TeilNo: alt.TeilNo, Teil: neu})
	}

	for _, alt := range bestand {
		if alt.Aktiv && !inhalt.Vorhanden[artikelSchluessel(alt.ArtikelNr)] {
			ergebnis.Entfallen = append(ergebnis.Entfallen, alt)
		}
	}
	return ergebnis, updates
}

// ImportErsatzteile gleicht den Katalog mit der Excel ab. Mit vorschau wird
// nur berechnet, nichts geschrieben. Uebernommen wird ganz oder gar nicht.
func ImportErsatzteile(r io.Reader, vorschau bool) (ErsatzteilImportErgebnis, error) {
	inhalt, leseErr := liesErsatzteilExcel(r)
	if leseErr != nil {
		return ErsatzteilImportErgebnis{}, leseErr
	}

	tx, txErr := db.Begin()
	if txErr != nil {
		return ErsatzteilImportErgebnis{}, txErr
	}
	// Nach einem Commit wirkungslos.
	defer tx.Rollback()

	bestand, bestandErr := leseErsatzteile(tx, false)
	if bestandErr != nil {
		return ErsatzteilImportErgebnis{}, bestandErr
	}
	ergebnis, updates := vergleicheErsatzteile(inhalt, bestand)
	if vorschau {
		return ergebnis, nil
	}

	for _, t := range ergebnis.Neu {
		if _, execErr := tx.Exec("INSERT INTO atemschutzpflegestelle_ersatzteile (ARTIKEL_NR, HERSTELLER, BEZEICHNUNG, PE, PREIS, PREIS_DATUM, IS_ACTIVE) VALUES(?,?,?,?,?,?,1)",
			t.ArtikelNr, t.Hersteller, t.Bezeichnung, oderNull(t.PE), centAlsDezimal(t.PreisCent), oderNull(t.PreisDatum)); execErr != nil {
			return ErsatzteilImportErgebnis{}, execErr
		}
	}
	for _, u := range updates {
		t := u.Teil
		if _, execErr := tx.Exec("UPDATE atemschutzpflegestelle_ersatzteile SET ARTIKEL_NR = ?, HERSTELLER = ?, BEZEICHNUNG = ?, PE = ?, PREIS = ?, PREIS_DATUM = ?, IS_ACTIVE = 1 WHERE TEIL_NO = ?",
			t.ArtikelNr, t.Hersteller, t.Bezeichnung, oderNull(t.PE), centAlsDezimal(t.PreisCent), oderNull(t.PreisDatum), u.TeilNo); execErr != nil {
			return ErsatzteilImportErgebnis{}, execErr
		}
	}
	for _, t := range ergebnis.Entfallen {
		if _, execErr := tx.Exec("UPDATE atemschutzpflegestelle_ersatzteile SET IS_ACTIVE = 0 WHERE TEIL_NO = ?", t.TeilNo); execErr != nil {
			return ErsatzteilImportErgebnis{}, execErr
		}
	}
	return ergebnis, tx.Commit()
}

func oderNull(wert string) sql.NullString {
	return sql.NullString{String: wert, Valid: wert != ""}
}

// centAlsDezimal als Text, damit der Weg in die DECIMAL-Spalte ohne
// Gleitkommazahl auskommt.
func centAlsDezimal(cent int64) string {
	return fmt.Sprintf("%d.%02d", cent/100, cent%100)
}
