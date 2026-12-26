package controller

import (
	"database/sql"
	"errors"
	. "ffAPI/models"
	"time"
)

const (
	FunktionGeraetewart = 1
	FunktionAdmin       = 2

	maxAnzahl = 9999
)

// ErrKeinRecht: der Eintrag gehoert einem anderen Geraetewart.
var ErrKeinRecht = errors.New("keine berechtigung fuer diesen eintrag")

// ErrNichtGefunden: der Eintrag existiert nicht (mehr).
var ErrNichtGefunden = errors.New("eintrag nicht gefunden")

// abfrager deckt *sql.DB und *sql.Tx ab.
type abfrager interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func leseErsatzteile(q abfrager, nurAktive bool) ([]Ersatzteil, error) {
	statement := "SELECT TEIL_NO, ARTIKEL_NR, HERSTELLER, BEZEICHNUNG, IFNULL(PE, ''), CAST(PREIS * 100 AS SIGNED), IFNULL(DATE_FORMAT(PREIS_DATUM, '%Y-%m-%d'), ''), IS_ACTIVE FROM atemschutzpflegestelle_ersatzteile"
	if nurAktive {
		statement += " WHERE IS_ACTIVE = 1"
	}
	statement += " ORDER BY BEZEICHNUNG, ARTIKEL_NR"

	rows, queryErr := q.Query(statement)
	if queryErr != nil {
		return nil, queryErr
	}
	defer rows.Close()

	teile := []Ersatzteil{}
	for rows.Next() {
		var t Ersatzteil
		if scanErr := rows.Scan(&t.TeilNo, &t.ArtikelNr, &t.Hersteller, &t.Bezeichnung, &t.PE, &t.PreisCent, &t.PreisDatum, &t.Aktiv); scanErr != nil {
			return nil, scanErr
		}
		teile = append(teile, t)
	}
	return teile, rows.Err()
}

func GetErsatzteile() ([]Ersatzteil, error) {
	return leseErsatzteile(db, true)
}

// GetErsatzteilVerbrauch liefert alle Eintraege eines Jahres, neueste zuerst.
// Der Preis ist immer der aktuelle aus dem Katalog.
func GetErsatzteilVerbrauch(year int) ([]ErsatzteilVerbrauch, error) {
	rows, queryErr := db.Query(`SELECT
	v.VERBRAUCH_NO, v.TEIL_NO, t.ARTIKEL_NR, t.HERSTELLER, t.BEZEICHNUNG,
	CAST(t.PREIS * 100 AS SIGNED),
	v.CITY_NO, IFNULL(c.CITY_NAME, ''),
	v.PERS_NO, IFNULL(CONCAT(p.FIRSTNAME, ' ', p.LASTNAME), ''),
	DATE_FORMAT(v.DATE_WORK, '%Y-%m-%d'), v.ANZAHL
FROM
	atemschutzpflegestelle_ersatzteil_verbrauch v
inner join atemschutzpflegestelle_ersatzteile t on
	v.TEIL_NO = t.TEIL_NO
left join atemschutzpflegestelle_cities c on
	v.CITY_NO = c.CITY_NO
left join pers p on
	v.PERS_NO = p.PERS_NO
WHERE
	YEAR(v.DATE_WORK) = ?
ORDER BY
	v.DATE_WORK desc, v.VERBRAUCH_NO desc`, year)
	if queryErr != nil {
		return nil, queryErr
	}
	defer rows.Close()

	eintraege := []ErsatzteilVerbrauch{}
	for rows.Next() {
		var v ErsatzteilVerbrauch
		if scanErr := rows.Scan(&v.VerbrauchNo, &v.TeilNo, &v.ArtikelNr, &v.Hersteller, &v.Bezeichnung, &v.PreisCent, &v.CityNo, &v.City, &v.PersNo, &v.Name, &v.DateWork, &v.Anzahl); scanErr != nil {
			return nil, scanErr
		}
		eintraege = append(eintraege, v)
	}
	return eintraege, rows.Err()
}

func pruefeVerbrauch(city int, datum string, anzahl int) error {
	if city <= 0 {
		return EingabeFehler{"Bitte eine Feuerwehr wählen."}
	}
	if _, parseErr := time.Parse(time.DateOnly, datum); parseErr != nil {
		return EingabeFehler{"Bitte ein gültiges Datum wählen."}
	}
	if anzahl < 1 || anzahl > maxAnzahl {
		return EingabeFehler{"Die Anzahl muss zwischen 1 und 9999 liegen."}
	}
	return nil
}

// CreateErsatzteilVerbrauch legt alle Positionen an oder keine. Geraetewarte
// erfassen immer auf den eigenen Namen, egal was die Anfrage enthaelt.
func CreateErsatzteilVerbrauch(neu ErsatzteilVerbrauchNeu, person AuthPerson) error {
	if len(neu.Positionen) == 0 {
		return EingabeFehler{"Bitte mindestens ein Ersatzteil wählen."}
	}
	for _, position := range neu.Positionen {
		if pruefErr := pruefeVerbrauch(neu.City, neu.DateWork, position.Anzahl); pruefErr != nil {
			return pruefErr
		}
	}
	persNo := person.PersNo
	if person.FunctionNo == FunktionAdmin && neu.User > 0 {
		persNo = neu.User
	}

	tx, txErr := db.Begin()
	if txErr != nil {
		return txErr
	}
	defer tx.Rollback()

	for _, position := range neu.Positionen {
		// INSERT ... SELECT: nur aktive Teile. Ein Artikel kann zwischen dem
		// Laden der Seite und dem Speichern durch einen Upload entfallen sein.
		result, execErr := tx.Exec("INSERT INTO atemschutzpflegestelle_ersatzteil_verbrauch (TEIL_NO, CITY_NO, PERS_NO, DATE_WORK, ANZAHL) SELECT TEIL_NO, ?, ?, ?, ? FROM atemschutzpflegestelle_ersatzteile WHERE TEIL_NO = ? AND IS_ACTIVE = 1",
			neu.City, persNo, neu.DateWork, position.Anzahl, position.TeilNo)
		if execErr != nil {
			return execErr
		}
		if anzahl, anzahlErr := result.RowsAffected(); anzahlErr != nil {
			return anzahlErr
		} else if anzahl != 1 {
			return EingabeFehler{"Ein Ersatzteil ist nicht mehr im Katalog. Bitte die Seite neu laden."}
		}
	}
	return tx.Commit()
}

// pruefeEigentum: Admins duerfen jeden Eintrag aendern, Geraetewarte nur die
// eigenen.
func pruefeEigentum(verbrauchNo int, person AuthPerson) error {
	var persNo int
	scanErr := db.QueryRow("SELECT PERS_NO FROM atemschutzpflegestelle_ersatzteil_verbrauch WHERE VERBRAUCH_NO = ?", verbrauchNo).Scan(&persNo)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return ErrNichtGefunden
	}
	if scanErr != nil {
		return scanErr
	}
	if person.FunctionNo != FunktionAdmin && persNo != person.PersNo {
		return ErrKeinRecht
	}
	return nil
}

func UpdateErsatzteilVerbrauch(update ErsatzteilVerbrauchUpdate, person AuthPerson) error {
	if pruefErr := pruefeVerbrauch(update.City, update.DateWork, update.Anzahl); pruefErr != nil {
		return pruefErr
	}
	if rechtErr := pruefeEigentum(update.VerbrauchNo, person); rechtErr != nil {
		return rechtErr
	}
	_, execErr := ExecuteDDLErr("UPDATE atemschutzpflegestelle_ersatzteil_verbrauch SET CITY_NO = ?, DATE_WORK = ?, ANZAHL = ? WHERE VERBRAUCH_NO = ?", update.City, update.DateWork, update.Anzahl, update.VerbrauchNo)
	return execErr
}

func DeleteErsatzteilVerbrauch(verbrauchNo int, person AuthPerson) error {
	if rechtErr := pruefeEigentum(verbrauchNo, person); rechtErr != nil {
		return rechtErr
	}
	_, execErr := ExecuteDDLErr("DELETE FROM atemschutzpflegestelle_ersatzteil_verbrauch WHERE VERBRAUCH_NO = ?", verbrauchNo)
	return execErr
}
