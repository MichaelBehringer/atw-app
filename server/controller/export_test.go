package controller

import "database/sql"

// SetzeTestDB fuer Tests ausserhalb des Pakets (controller_test).
func SetzeTestDB(neu *sql.DB) (zurueck func()) {
	vorher := db
	db = neu
	return func() { db = vorher }
}
