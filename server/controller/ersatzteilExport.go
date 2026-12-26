package controller

import (
	"cmp"
	. "ffAPI/models"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

const nettoHinweis = "Alle Preise netto, zzgl. MwSt."

// excelBlatt schreibt Zeile fuer Zeile. Der StreamWriter ist hier nicht wegen
// der Groesse gewaehlt: nur er speichert zu einer Formel auch das Ergebnis als
// Zahl. Ohne gespeichertes Ergebnis zeigen Vorschauen am Handy leere Zellen.
type excelBlatt struct {
	sw    *excelize.StreamWriter
	zeile int
	stile excelStile
}

type excelStile struct {
	titel, untertitel, kopf, text, datum, zahl, euro, summeText, summeZahl, summeEuro, hinweis int
}

func neueExcelStile(f *excelize.File) (excelStile, error) {
	var s excelStile
	rahmen := []excelize.Border{}
	for _, seite := range []string{"left", "right", "top", "bottom"} {
		rahmen = append(rahmen, excelize.Border{Type: seite, Color: "BFBFBF", Style: 1})
	}
	grau := excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"D9D9D9"}}
	fett := &excelize.Font{Bold: true}
	euro := `#,##0.00\ "€"`
	datum := "dd.mm.yyyy"
	oben := &excelize.Alignment{Vertical: "top"}
	umbruch := &excelize.Alignment{Vertical: "top", WrapText: true}

	for _, eintrag := range []struct {
		ziel *int
		stil excelize.Style
	}{
		{&s.titel, excelize.Style{Font: &excelize.Font{Bold: true, Size: 16}}},
		{&s.untertitel, excelize.Style{Font: &excelize.Font{Bold: true, Size: 12}}},
		{&s.kopf, excelize.Style{Font: fett, Fill: grau, Border: rahmen, Alignment: umbruch}},
		// 49 ist das Textformat: Artikelnummern bleiben Text.
		{&s.text, excelize.Style{NumFmt: 49, Border: rahmen, Alignment: umbruch}},
		{&s.datum, excelize.Style{CustomNumFmt: &datum, Border: rahmen, Alignment: &excelize.Alignment{Vertical: "top", Horizontal: "left"}}},
		{&s.zahl, excelize.Style{NumFmt: 3, Border: rahmen, Alignment: oben}},
		{&s.euro, excelize.Style{CustomNumFmt: &euro, Border: rahmen, Alignment: oben}},
		{&s.summeText, excelize.Style{Font: fett, Fill: grau, Border: rahmen}},
		{&s.summeZahl, excelize.Style{Font: fett, Fill: grau, Border: rahmen, NumFmt: 3}},
		{&s.summeEuro, excelize.Style{Font: fett, Fill: grau, Border: rahmen, CustomNumFmt: &euro}},
		{&s.hinweis, excelize.Style{Font: &excelize.Font{Italic: true}}},
	} {
		id, stilErr := f.NewStyle(&eintrag.stil)
		if stilErr != nil {
			return s, stilErr
		}
		*eintrag.ziel = id
	}
	return s, nil
}

func neuesExcelBlatt(f *excelize.File, name string, breiten []float64) (*excelBlatt, error) {
	stile, stilErr := neueExcelStile(f)
	if stilErr != nil {
		return nil, stilErr
	}

	// A4 quer, auf Seitenbreite eingepasst, beliebig viele Seiten lang.
	a4, quer, breit, hoch, einpassen := 9, "landscape", 1, 0, true
	if layoutErr := f.SetPageLayout(name, &excelize.PageLayoutOptions{Size: &a4, Orientation: &quer, FitToWidth: &breit, FitToHeight: &hoch}); layoutErr != nil {
		return nil, layoutErr
	}
	if propsErr := f.SetSheetProps(name, &excelize.SheetPropsOptions{FitToPage: &einpassen}); propsErr != nil {
		return nil, propsErr
	}

	sw, swErr := f.NewStreamWriter(name)
	if swErr != nil {
		return nil, swErr
	}
	for i, breite := range breiten {
		if breiteErr := sw.SetColWidth(i+1, i+1, breite); breiteErr != nil {
			return nil, breiteErr
		}
	}
	return &excelBlatt{sw: sw, zeile: 1, stile: stile}, nil
}

func (b *excelBlatt) schreibe(zellen ...any) error {
	rowErr := b.sw.SetRow("A"+strconv.Itoa(b.zeile), zellen)
	b.zeile++
	return rowErr
}

func (b *excelBlatt) kopf(titel, untertitel string, spalten ...string) error {
	if zeileErr := b.schreibe(excelize.Cell{StyleID: b.stile.titel, Value: titel}); zeileErr != nil {
		return zeileErr
	}
	if zeileErr := b.schreibe(excelize.Cell{StyleID: b.stile.untertitel, Value: untertitel}); zeileErr != nil {
		return zeileErr
	}
	b.zeile++
	zellen := []any{}
	for _, spalte := range spalten {
		zellen = append(zellen, excelize.Cell{StyleID: b.stile.kopf, Value: spalte})
	}
	return b.schreibe(zellen...)
}

func (b *excelBlatt) ende() error {
	b.zeile++
	if zeileErr := b.schreibe(excelize.Cell{StyleID: b.stile.hinweis, Value: nettoHinweis}); zeileErr != nil {
		return zeileErr
	}
	return b.sw.Flush()
}

func inEuro(cent int64) float64 { return float64(cent) / 100 }

func excelAlsBytes(f *excelize.File) ([]byte, error) {
	puffer, schreibErr := f.WriteToBuffer()
	if schreibErr != nil {
		return nil, schreibErr
	}
	return puffer.Bytes(), nil
}

// erstelleFeuerwehrExcel: die Abrechnung einer Feuerwehr, aelteste zuerst.
func erstelleFeuerwehrExcel(cityName string, year int, eintraege []ErsatzteilVerbrauch) ([]byte, error) {
	eintraege = slices.Clone(eintraege)
	slices.SortStableFunc(eintraege, func(a, b ErsatzteilVerbrauch) int {
		return cmp.Or(cmp.Compare(a.DateWork, b.DateWork), cmp.Compare(a.VerbrauchNo, b.VerbrauchNo))
	})

	f := excelize.NewFile()
	defer f.Close()
	const name = "Ersatzteile"
	if nameErr := f.SetSheetName("Sheet1", name); nameErr != nil {
		return nil, nameErr
	}
	b, blattErr := neuesExcelBlatt(f, name, []float64{12, 16, 16, 55, 9, 16, 16, 24})
	if blattErr != nil {
		return nil, blattErr
	}
	if kopfErr := b.kopf(cityName, "Ersatzteile "+strconv.Itoa(year), "Datum", "Hersteller", "Artikel-Nr.", "Bezeichnung", "Anzahl", "Einzelpreis netto", "Betrag netto", "Gerätewart"); kopfErr != nil {
		return nil, kopfErr
	}

	s := b.stile
	erste := b.zeile
	var summe int64
	for _, e := range eintraege {
		datum, datumErr := time.Parse(time.DateOnly, e.DateWork)
		if datumErr != nil {
			return nil, datumErr
		}
		betrag := int64(e.Anzahl) * e.PreisCent
		summe += betrag
		if zeileErr := b.schreibe(
			excelize.Cell{StyleID: s.datum, Value: datum},
			excelize.Cell{StyleID: s.text, Value: e.Hersteller},
			excelize.Cell{StyleID: s.text, Value: e.ArtikelNr},
			excelize.Cell{StyleID: s.text, Value: e.Bezeichnung},
			excelize.Cell{StyleID: s.zahl, Value: e.Anzahl},
			excelize.Cell{StyleID: s.euro, Value: inEuro(e.PreisCent)},
			excelize.Cell{StyleID: s.euro, Formula: fmt.Sprintf("E%d*F%d", b.zeile, b.zeile), Value: inEuro(betrag)},
			excelize.Cell{StyleID: s.text, Value: e.Name},
		); zeileErr != nil {
			return nil, zeileErr
		}
	}
	leer := excelize.Cell{StyleID: s.summeText, Value: ""}
	if zeileErr := b.schreibe(
		excelize.Cell{StyleID: s.summeText, Value: "Summe netto"}, leer, leer, leer, leer, leer,
		excelize.Cell{StyleID: s.summeEuro, Formula: fmt.Sprintf("SUM(G%d:G%d)", erste, b.zeile-1), Value: inEuro(summe)},
		leer,
	); zeileErr != nil {
		return nil, zeileErr
	}
	if endeErr := b.ende(); endeErr != nil {
		return nil, endeErr
	}
	return excelAlsBytes(f)
}

// erstelleGesamtExcel: Summe je Feuerwehr und Menge je Artikel.
func erstelleGesamtExcel(year int, eintraege []ErsatzteilVerbrauch) ([]byte, error) {
	type stadt struct {
		name string
		cent int64
	}
	type artikel struct {
		teil   ErsatzteilVerbrauch
		anzahl int
	}
	staedte := map[int]*stadt{}
	teile := map[int]*artikel{}
	var summe int64
	for _, e := range eintraege {
		if staedte[e.CityNo] == nil {
			staedte[e.CityNo] = &stadt{name: e.City}
		}
		if teile[e.TeilNo] == nil {
			teile[e.TeilNo] = &artikel{teil: e}
		}
		betrag := int64(e.Anzahl) * e.PreisCent
		staedte[e.CityNo].cent += betrag
		teile[e.TeilNo].anzahl += e.Anzahl
		summe += betrag
	}
	stadtListe := []*stadt{}
	for _, st := range staedte {
		stadtListe = append(stadtListe, st)
	}
	slices.SortFunc(stadtListe, func(a, b *stadt) int { return strings.Compare(a.name, b.name) })
	teilListe := []*artikel{}
	for _, t := range teile {
		teilListe = append(teilListe, t)
	}
	slices.SortFunc(teilListe, func(a, b *artikel) int {
		return cmp.Or(strings.Compare(a.teil.Hersteller, b.teil.Hersteller), strings.Compare(a.teil.ArtikelNr, b.teil.ArtikelNr))
	})

	f := excelize.NewFile()
	defer f.Close()
	const blattStadt, blattTeil = "Je Feuerwehr", "Je Artikel"
	if nameErr := f.SetSheetName("Sheet1", blattStadt); nameErr != nil {
		return nil, nameErr
	}
	if _, blattErr := f.NewSheet(blattTeil); blattErr != nil {
		return nil, blattErr
	}
	untertitel := "Ersatzteile " + strconv.Itoa(year)

	b, blattErr := neuesExcelBlatt(f, blattStadt, []float64{40, 18})
	if blattErr != nil {
		return nil, blattErr
	}
	s := b.stile
	if kopfErr := b.kopf("Alle Feuerwehren", untertitel, "Feuerwehr", "Betrag netto"); kopfErr != nil {
		return nil, kopfErr
	}
	erste := b.zeile
	for _, st := range stadtListe {
		if zeileErr := b.schreibe(
			excelize.Cell{StyleID: s.text, Value: st.name},
			excelize.Cell{StyleID: s.euro, Value: inEuro(st.cent)},
		); zeileErr != nil {
			return nil, zeileErr
		}
	}
	if zeileErr := b.schreibe(
		excelize.Cell{StyleID: s.summeText, Value: "Summe netto"},
		excelize.Cell{StyleID: s.summeEuro, Formula: fmt.Sprintf("SUM(B%d:B%d)", erste, b.zeile-1), Value: inEuro(summe)},
	); zeileErr != nil {
		return nil, zeileErr
	}
	if endeErr := b.ende(); endeErr != nil {
		return nil, endeErr
	}

	b, blattErr = neuesExcelBlatt(f, blattTeil, []float64{16, 16, 55, 9, 16, 16})
	if blattErr != nil {
		return nil, blattErr
	}
	s = b.stile
	if kopfErr := b.kopf("Alle Feuerwehren", untertitel, "Hersteller", "Artikel-Nr.", "Bezeichnung", "Anzahl", "Einzelpreis netto", "Betrag netto"); kopfErr != nil {
		return nil, kopfErr
	}
	erste = b.zeile
	anzahl := 0
	for _, t := range teilListe {
		anzahl += t.anzahl
		if zeileErr := b.schreibe(
			excelize.Cell{StyleID: s.text, Value: t.teil.Hersteller},
			excelize.Cell{StyleID: s.text, Value: t.teil.ArtikelNr},
			excelize.Cell{StyleID: s.text, Value: t.teil.Bezeichnung},
			excelize.Cell{StyleID: s.zahl, Value: t.anzahl},
			excelize.Cell{StyleID: s.euro, Value: inEuro(t.teil.PreisCent)},
			excelize.Cell{StyleID: s.euro, Formula: fmt.Sprintf("D%d*E%d", b.zeile, b.zeile), Value: inEuro(int64(t.anzahl) * t.teil.PreisCent)},
		); zeileErr != nil {
			return nil, zeileErr
		}
	}
	leer := excelize.Cell{StyleID: s.summeText, Value: ""}
	if zeileErr := b.schreibe(
		excelize.Cell{StyleID: s.summeText, Value: "Summe netto"}, leer, leer,
		excelize.Cell{StyleID: s.summeZahl, Formula: fmt.Sprintf("SUM(D%d:D%d)", erste, b.zeile-1), Value: anzahl},
		leer,
		excelize.Cell{StyleID: s.summeEuro, Formula: fmt.Sprintf("SUM(F%d:F%d)", erste, b.zeile-1), Value: inEuro(summe)},
	); zeileErr != nil {
		return nil, zeileErr
	}
	if endeErr := b.ende(); endeErr != nil {
		return nil, endeErr
	}
	return excelAlsBytes(f)
}
