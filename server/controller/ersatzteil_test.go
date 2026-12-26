package controller

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	. "ffAPI/models"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/xuri/excelize/v2"
)

var testKopf = []any{"Hersteller", "Artikel-Nr.", "Artikelbezeichnung", "PE", "Einzelpreis\nohne MwSt ", "Datum"}

func testExcel(t *testing.T, blatt string, zeilen ...[]any) *bytes.Reader {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", blatt); err != nil {
		t.Fatal(err)
	}
	for i, zeile := range zeilen {
		ziel, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow(blatt, ziel, &zeile); err != nil {
			t.Fatal(err)
		}
	}
	puffer, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(puffer.Bytes())
}

func TestLiesErsatzteilExcel(t *testing.T) {
	inhalt, err := liesErsatzteilExcel(testExcel(t, "Preise", testKopf,
		[]any{"MSA Auer", 10020783, "Mitteldruckleitung", 1, 103.5, 45230, 99.0, 43000},
		[]any{"Dräger", "D17409", "O-Ring\n11x2,5", "10?", 1.78, 45609},
		[]any{"Dräger", "00123", "Führende Nullen", nil, "1.234,50", nil},
		[]any{},
		[]any{"Dräger", "X1", "Ohne Preis", 1, nil, nil},
		[]any{"Dräger", nil, "Ohne Nummer", 1, 5, nil},
		[]any{"Dräger", "d17409", "Doppelt", 1, 5, nil},
		[]any{"Dräger", "X2", nil, 1, 5, nil},
		[]any{"Dräger", "X3", "Negativ", 1, -5, nil},
	))
	if err != nil {
		t.Fatal(err)
	}
	erwartet := []Ersatzteil{
		{ArtikelNr: "10020783", Hersteller: "MSA Auer", Bezeichnung: "Mitteldruckleitung", PE: "1", PreisCent: 10350, PreisDatum: "2023-10-31", Aktiv: true},
		{ArtikelNr: "D17409", Hersteller: "Dräger", Bezeichnung: "O-Ring 11x2,5", PE: "10?", PreisCent: 178, PreisDatum: "2024-11-13", Aktiv: true},
		{ArtikelNr: "00123", Hersteller: "Dräger", Bezeichnung: "Führende Nullen", PreisCent: 123450, Aktiv: true},
	}
	if len(inhalt.Teile) != len(erwartet) {
		t.Fatalf("Teile: %+v", inhalt.Teile)
	}
	for i := range erwartet {
		if inhalt.Teile[i] != erwartet[i] {
			t.Errorf("Teil %d:\n ist  %+v\n soll %+v", i, inhalt.Teile[i], erwartet[i])
		}
	}
	zeilen := []int{}
	for _, f := range inhalt.Fehler {
		zeilen = append(zeilen, f.Zeile)
	}
	if len(zeilen) != 5 || zeilen[0] != 6 || zeilen[4] != 10 {
		t.Errorf("Fehlerzeilen %v (%+v)", zeilen, inhalt.Fehler)
	}
}

func TestExcelMitExponentSchreibweise(t *testing.T) {
	// So steht es in der echten Datei, exportiert aus Google Sheets.
	if nr := zahlOhneExponent("1.0020783E7"); nr != "10020783" {
		t.Errorf("Artikelnummer %q", nr)
	}
}

func TestLiesErsatzteilExcelLehntFalscheDateienAb(t *testing.T) {
	faelle := map[string]*bytes.Reader{
		"keine Excel":    bytes.NewReader([]byte("hallo")),
		"falsches Blatt": testExcel(t, "Denzel", testKopf, []any{"a", "b", "c", 1, 1}),
		"falscher Kopf":  testExcel(t, "Preise", []any{"Artikel-Nr.", "Hersteller"}, []any{"a", "b", "c", 1, 1}),
		"keine Artikel":  testExcel(t, "Preise", testKopf),
	}
	for name, datei := range faelle {
		_, err := liesErsatzteilExcel(datei)
		var eingabe EingabeFehler
		if !errors.As(err, &eingabe) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestVergleicheErsatzteile(t *testing.T) {
	teil := func(no int, nr string, cent int64, aktiv bool) Ersatzteil {
		return Ersatzteil{TeilNo: no, ArtikelNr: nr, Bezeichnung: nr, PreisCent: cent, Aktiv: aktiv}
	}
	inhalt := excelInhalt{
		Teile: []Ersatzteil{teil(0, "GLEICH", 1, true), teil(0, "TEURER", 20, true), teil(0, "ZURUECK", 5, true), teil(0, "NEU", 7, true)},
		Vorhanden: map[string]bool{
			"GLEICH": true, "TEURER": true, "ZURUECK": true, "NEU": true, "FEHLERHAFT": true,
		},
	}
	bestand := []Ersatzteil{
		teil(1, "GLEICH", 1, true), teil(2, "TEURER", 10, true), teil(3, "ZURUECK", 5, false),
		teil(4, "WEG", 1, true), teil(5, "FEHLERHAFT", 1, true), teil(6, "SCHONWEG", 1, false),
	}
	e, updates := vergleicheErsatzteile(inhalt, bestand)

	if e.Unveraendert != 1 || len(e.Neu) != 1 || e.Neu[0].ArtikelNr != "NEU" {
		t.Errorf("neu/unveraendert: %+v", e)
	}
	if len(e.Geaendert) != 1 || e.Geaendert[0].PreisAltCent != 10 || e.Geaendert[0].PreisNeuCent != 20 {
		t.Errorf("geaendert: %+v", e.Geaendert)
	}
	if len(e.Reaktiviert) != 1 || e.Reaktiviert[0].ArtikelNr != "ZURUECK" {
		t.Errorf("reaktiviert: %+v", e.Reaktiviert)
	}
	// Eine fehlerhafte Zeile blendet den Artikel nicht aus.
	if len(e.Entfallen) != 1 || e.Entfallen[0].ArtikelNr != "WEG" {
		t.Errorf("entfallen: %+v", e.Entfallen)
	}
	if len(updates) != 2 || updates[0].TeilNo != 2 || updates[1].TeilNo != 3 {
		t.Errorf("updates: %+v", updates)
	}
}

func teileZeilen() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"no", "nr", "her", "bez", "pe", "preis", "datum", "aktiv"})
}

func TestImportVorschauSchreibtNichts(t *testing.T) {
	mock := mitMockDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery("FROM atemschutzpflegestelle_ersatzteile").WillReturnRows(teileZeilen())
	mock.ExpectRollback()

	e, err := ImportErsatzteile(testExcel(t, "Preise", testKopf, []any{"Dräger", "A1", "Teil", 1, 2.5, 45230}), true)
	if err != nil || len(e.Neu) != 1 {
		t.Fatalf("%+v %v", e, err)
	}
	pruefeErwartungen(t, mock)
}

func TestImportUebernimmt(t *testing.T) {
	mock := mitMockDB(t)
	mock.ExpectBegin()
	mock.ExpectQuery("FROM atemschutzpflegestelle_ersatzteile").WillReturnRows(teileZeilen().
		AddRow(1, "A1", "Dräger", "Teil", "1", 200, "", 1).
		AddRow(2, "WEG", "Dräger", "Alt", "", 100, "", 1))
	mock.ExpectExec("INSERT INTO atemschutzpflegestelle_ersatzteile").
		WithArgs("A2", "Dräger", "Neu", nil, "0.32", nil).WillReturnResult(sqlmock.NewResult(3, 1))
	mock.ExpectExec("UPDATE atemschutzpflegestelle_ersatzteile SET ARTIKEL_NR").
		WithArgs("A1", "Dräger", "Teil", "1", "2.50", "2023-10-31", 1).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("SET IS_ACTIVE = 0").WithArgs(2).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if _, err := ImportErsatzteile(testExcel(t, "Preise", testKopf,
		[]any{"Dräger", "A1", "Teil", 1, 2.5, 45230},
		[]any{"Dräger", "A2", "Neu", nil, 0.32, nil}), false); err != nil {
		t.Fatal(err)
	}
	pruefeErwartungen(t, mock)
}

func TestCreateVerbrauchErzwingtEigenenNamen(t *testing.T) {
	for _, fall := range []struct{ funktion, erwartet int }{{FunktionGeraetewart, 7}, {FunktionAdmin, 99}} {
		mock := mitMockDB(t)
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO atemschutzpflegestelle_ersatzteil_verbrauch").
			WithArgs(3, fall.erwartet, "2026-12-26", 4, 11).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()
		neu := ErsatzteilVerbrauchNeu{City: 3, User: 99, DateWork: "2026-12-26", Positionen: []ErsatzteilPosition{{TeilNo: 11, Anzahl: 4}}}
		if err := CreateErsatzteilVerbrauch(neu, AuthPerson{PersNo: 7, FunctionNo: fall.funktion}); err != nil {
			t.Fatal(err)
		}
		pruefeErwartungen(t, mock)
	}
}

func TestCreateVerbrauchGanzOderGarNicht(t *testing.T) {
	mock := mitMockDB(t)
	mock.ExpectBegin()
	mock.ExpectExec("INSERT").WillReturnResult(sqlmock.NewResult(1, 1))
	// Zweites Teil inzwischen ausgeblendet.
	mock.ExpectExec("INSERT").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()
	neu := ErsatzteilVerbrauchNeu{City: 3, DateWork: "2026-12-26", Positionen: []ErsatzteilPosition{{TeilNo: 1, Anzahl: 1}, {TeilNo: 2, Anzahl: 1}}}
	var eingabe EingabeFehler
	if err := CreateErsatzteilVerbrauch(neu, AuthPerson{PersNo: 7, FunctionNo: 1}); !errors.As(err, &eingabe) {
		t.Fatalf("%v", err)
	}
	pruefeErwartungen(t, mock)
}

func TestCreateVerbrauchPrueftEingaben(t *testing.T) {
	mock := mitMockDB(t)
	pos := []ErsatzteilPosition{{TeilNo: 1, Anzahl: 1}}
	for _, neu := range []ErsatzteilVerbrauchNeu{
		{City: 3, DateWork: "2026-12-26"},
		{City: 0, DateWork: "2026-12-26", Positionen: pos},
		{City: 3, DateWork: "26.12.2026", Positionen: pos},
		{City: 3, DateWork: "2026-12-26", Positionen: []ErsatzteilPosition{{TeilNo: 1, Anzahl: 0}}},
	} {
		if CreateErsatzteilVerbrauch(neu, AuthPerson{PersNo: 7, FunctionNo: 1}) == nil {
			t.Errorf("angenommen: %+v", neu)
		}
	}
	pruefeErwartungen(t, mock)
}

func TestVerbrauchAendernNurEigene(t *testing.T) {
	for _, fall := range []struct {
		funktion int
		fehler   error
	}{{FunktionGeraetewart, ErrKeinRecht}, {FunktionAdmin, nil}} {
		mock := mitMockDB(t)
		mock.ExpectQuery("SELECT PERS_NO").WithArgs(5).WillReturnRows(sqlmock.NewRows([]string{"p"}).AddRow(8))
		if fall.fehler == nil {
			mock.ExpectExec("DELETE FROM atemschutzpflegestelle_ersatzteil_verbrauch").WithArgs(5).WillReturnResult(sqlmock.NewResult(0, 1))
		}
		if err := DeleteErsatzteilVerbrauch(5, AuthPerson{PersNo: 7, FunctionNo: fall.funktion}); !errors.Is(err, fall.fehler) {
			t.Errorf("Funktion %d: %v", fall.funktion, err)
		}
		pruefeErwartungen(t, mock)
	}
}

func beispielVerbrauch() []ErsatzteilVerbrauch {
	return []ErsatzteilVerbrauch{
		{VerbrauchNo: 2, TeilNo: 1, ArtikelNr: "10020783", Hersteller: "MSA", Bezeichnung: "Leitung", PreisCent: 10350, CityNo: 17, City: "Altisheim/Leitheim", Name: "Max Muster", DateWork: "2026-05-02", Anzahl: 2},
		{VerbrauchNo: 1, TeilNo: 2, ArtikelNr: "3337215", Hersteller: "Dräger", Bezeichnung: "O-Ring", PreisCent: 32, CityNo: 17, City: "Altisheim/Leitheim", Name: "Max Muster", DateWork: "2026-01-15", Anzahl: 3},
		{VerbrauchNo: 3, TeilNo: 2, ArtikelNr: "3337215", Hersteller: "Dräger", Bezeichnung: "O-Ring", PreisCent: 32, CityNo: 2, City: "Amerbach", Name: "Max Muster", DateWork: "2026-06-01", Anzahl: 10},
	}
}

func pruefeZelle(t *testing.T, f *excelize.File, blatt, zelle, erwartet, formel string) {
	t.Helper()
	if wert, _ := f.GetCellValue(blatt, zelle, excelize.Options{RawCellValue: true}); wert != erwartet {
		t.Errorf("%s!%s = %q, erwartet %q", blatt, zelle, wert, erwartet)
	}
	if ist, _ := f.GetCellFormula(blatt, zelle); ist != formel {
		t.Errorf("%s!%s Formel %q, erwartet %q", blatt, zelle, ist, formel)
	}
	// Unabhaengig nachrechnen: gespeichertes Ergebnis und Formel muessen passen.
	if formel != "" {
		if berechnet, err := f.CalcCellValue(blatt, zelle, excelize.Options{RawCellValue: true}); err != nil || berechnet != erwartet {
			t.Errorf("%s!%s berechnet %q (%v), gespeichert %q", blatt, zelle, berechnet, err, erwartet)
		}
	}
}

func TestExcelExport(t *testing.T) {
	daten, err := erstelleFeuerwehrExcel("Altisheim/Leitheim", 2026, beispielVerbrauch()[:2])
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(daten))
	if err != nil {
		t.Fatal(err)
	}
	pruefeZelle(t, f, "Ersatzteile", "A1", "Altisheim/Leitheim", "")
	// Aelteste zuerst.
	pruefeZelle(t, f, "Ersatzteile", "C5", "3337215", "")
	pruefeZelle(t, f, "Ersatzteile", "G5", "0.96", "E5*F5")
	pruefeZelle(t, f, "Ersatzteile", "G6", "207", "E6*F6")
	pruefeZelle(t, f, "Ersatzteile", "G7", "207.96", "SUM(G5:G6)")
	pruefeZelle(t, f, "Ersatzteile", "A9", nettoHinweis, "")
	if datum, _ := f.GetCellValue("Ersatzteile", "A5"); datum != "15.01.2026" {
		t.Errorf("Datum %q", datum)
	}

	daten, err = erstelleGesamtExcel(2026, beispielVerbrauch())
	if err != nil {
		t.Fatal(err)
	}
	f, err = excelize.OpenReader(bytes.NewReader(daten))
	if err != nil {
		t.Fatal(err)
	}
	pruefeZelle(t, f, "Je Feuerwehr", "B7", "211.16", "SUM(B5:B6)")
	pruefeZelle(t, f, "Je Artikel", "D5", "13", "")
	pruefeZelle(t, f, "Je Artikel", "F7", "211.16", "SUM(F5:F6)")
	pruefeZelle(t, f, "Je Artikel", "D7", "15", "SUM(D5:D6)")
}

func TestAuswertungEnthaeltExcel(t *testing.T) {
	// CreateCityPDFs arbeitet mit Pfaden relativ zum Serververzeichnis.
	t.Chdir("..")
	mock := mitMockDB(t)
	mock.MatchExpectationsInOrder(false)
	mock.ExpectQuery("IS_ACTIVE desc, c.CITY_NO").WithArgs(2026, 2026).WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(17).AddRow(1))
	verbrauch := sqlmock.NewRows([]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"})
	for _, v := range beispielVerbrauch()[:2] {
		verbrauch.AddRow(v.VerbrauchNo, v.TeilNo, v.ArtikelNr, v.Hersteller, v.Bezeichnung, v.PreisCent, v.CityNo, v.City, v.PersNo, v.Name, v.DateWork, v.Anzahl)
	}
	mock.ExpectQuery("FROM\\s+atemschutzpflegestelle_ersatzteil_verbrauch").WithArgs(2026).WillReturnRows(verbrauch)
	for _, c := range []struct {
		no   int
		name string
	}{{17, "Altisheim/Leitheim"}, {1, "Wemding"}} {
		mock.ExpectQuery("select ac.CITY_NAME").WithArgs(c.no).WillReturnRows(sqlmock.NewRows([]string{"n"}).AddRow(c.name))
		mock.ExpectQuery("p.LASTNAME").WithArgs(c.no, 2026).WillReturnRows(sqlmock.NewRows([]string{"n"}))
	}

	mock.ExpectQuery("sum\\(d.TIME_WORK\\)").WithArgs(2026).WillReturnRows(sqlmock.NewRows([]string{"n"}))

	pfad, datei, err := CreateCityPDFs(2026)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(pfad + datei)
	archiv, err := zip.OpenReader(pfad + datei)
	if err != nil {
		t.Fatal(err)
	}
	defer archiv.Close()
	namen := []string{}
	for _, eintrag := range archiv.File {
		namen = append(namen, eintrag.Name)
	}
	erwartet := "Altisheim Leitheim.pdf|Altisheim Leitheim Ersatzteile.xlsx|Wemding.pdf|AGW.pdf|Ersatzteile Gesamt.xlsx"
	if strings.Join(namen, "|") != erwartet {
		t.Errorf("Inhalt %v", namen)
	}
}
