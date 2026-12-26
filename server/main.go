package main

import (
	"errors"
	. "ffAPI/controller"
	. "ffAPI/middleware"
	. "ffAPI/models"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	// Laedt server/.env, falls vorhanden. Fehlt die Datei, ist das kein Fehler -
	// im Container kommen die Werte aus docker-compose. Bereits gesetzte
	// Umgebungsvariablen werden nicht ueberschrieben, echte Env-Vars haben
	// also Vorrang vor der Datei.
	godotenv.Load()

	InitDB()
	defer CloseDB()

	router := gin.Default()
	config := cors.DefaultConfig()
	config.AllowAllOrigins = true
	config.AllowHeaders = []string{"Content-Type", "Content-Length", "Accept-Encoding", "Authorization", "Cache-Control"}

	router.Use(static.Serve("/", static.LocalFile("ressources/build", true)))

	router.Use(cors.New(config))
	router.POST("/login", login)
	router.GET("/checkToken", AuthUser(), checkToken)

	router.GET("/pers", AuthUser(), pers)
	router.GET("/persExtra", AuthUser(), persExtra)
	router.GET("/cities", AuthUser(), cities)
	router.GET("/function", AuthUser(), function)
	router.POST("/search", AuthUser(), search)
	router.POST("/searchOpen", searchOpen)
	router.POST("/password", AuthUser(), updatePassword)

	router.GET("/entry/:id", AuthUser(), getEntry)
	router.PUT("/createEntry", AuthUser(), createEntry)
	router.PUT("/saveEntry", AuthUser(), saveEntry)
	router.PUT("/createEntryProposal", AuthUser(), createEntryProposal)
	router.DELETE("/deleteEntry", AuthUser(), deleteEntry)
	router.POST("/updateEntry", AuthUser(), updateEntry)
	router.POST("/updateEntryTree", AuthUser(), updateEntryTree)
	router.PUT("/createExtraEntry", AuthUser(), createExtraEntry)

	router.PUT("/createUser", AuthUser(), createUser)
	router.POST("/updateUser", AuthUser(), updateUser)
	router.DELETE("/deleteUser", AuthUser(), deleteUser)

	router.PUT("/createCity", AuthUser(), createCity)
	router.POST("/updateCity", AuthUser(), updateCity)
	router.DELETE("/deleteCity", AuthUser(), deleteCity)

	// Ersatzteile pflegt nur die Atemschutzwerkstatt, externe Feuerwehren haben
	// keinen Zugriff.
	werkstatt := AuthRolle(FunktionGeraetewart, FunktionAdmin)
	router.GET("/ersatzteile", AuthUser(), werkstatt, ersatzteile)
	router.POST("/ersatzteile/import", AuthUser(), AuthRolle(FunktionAdmin), importErsatzteile)
	router.GET("/ersatzteilVerbrauch", AuthUser(), werkstatt, ersatzteilVerbrauch)
	router.PUT("/ersatzteilVerbrauch", AuthUser(), werkstatt, createErsatzteilVerbrauch)
	router.POST("/ersatzteilVerbrauch", AuthUser(), werkstatt, updateErsatzteilVerbrauch)
	router.DELETE("/ersatzteilVerbrauch", AuthUser(), werkstatt, deleteErsatzteilVerbrauch)

	router.GET("/file", AuthUser(), AuthRolle(FunktionAdmin), file)

	adresse := Env("ATW_LISTEN_ADDR", ":8080")
	// Eigene Zeile, weil gin mit GIN_MODE=release beim Start nichts ausgibt.
	// Ohne sie ist "docker compose logs server" leer und man weiss nicht, ob der
	// Dienst laeuft oder gar nicht gestartet ist.
	log.Printf("Server lauscht auf %s", adresse)
	router.Run(adresse)
}

func login(c *gin.Context) {
	var login Login
	if bindErr := c.ShouldBindJSON(&login); bindErr != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}

	token, loginErr := DoLogin(login)
	switch {
	case errors.Is(loginErr, ErrAnmeldungFehlgeschlagen):
		// Falsche Zugangsdaten. Die Oberflaeche zeigt darauf "Benutzername oder
		// Passwort falsch".
		c.AbortWithStatus(http.StatusUnauthorized)
	case loginErr != nil:
		// Technischer Fehler, meist die Datenbank. Vorher war das von falschen
		// Zugangsdaten nicht zu unterscheiden und tauchte in keinem Log auf.
		log.Printf("Anmeldung fehlgeschlagen (technisch): %v", loginErr)
		c.AbortWithStatus(http.StatusInternalServerError)
	default:
		c.IndentedJSON(http.StatusOK, token)
	}
}

func checkToken(c *gin.Context) {
	tokenRes := CheckToken(c)
	c.IndentedJSON(http.StatusOK, tokenRes)
}

func pers(c *gin.Context) {
	persons := GetPersons()
	c.IndentedJSON(http.StatusOK, persons)
}

func persExtra(c *gin.Context) {
	persons := GetPersonsExtra()
	c.IndentedJSON(http.StatusOK, persons)
}

func function(c *gin.Context) {
	functions := GetFunctions()
	c.IndentedJSON(http.StatusOK, functions)
}

func cities(c *gin.Context) {
	cities := GetCities()
	c.IndentedJSON(http.StatusOK, cities)
}

func search(c *gin.Context) {
	var searchParam SearchParam
	c.BindJSON(&searchParam)
	searchResult := GetSearchResult(searchParam)
	c.IndentedJSON(http.StatusOK, searchResult)
}

func searchOpen(c *gin.Context) {
	var searchParam SearchParamExtra
	c.BindJSON(&searchParam)
	searchResult := GetSearchResultOpen(searchParam)
	c.IndentedJSON(http.StatusOK, searchResult)
}

func updatePassword(c *gin.Context) {
	var person PersonPassword
	c.BindJSON(&person)
	success := ResetPassword(person)
	if success {
		c.Status(http.StatusOK)
	} else {
		c.Status(http.StatusUnauthorized)
	}
}

func getEntry(c *gin.Context) {
	id := c.Param("id")
	entry := GetEntryByID(id)
	c.IndentedJSON(http.StatusOK, entry)
}

func createEntry(c *gin.Context) {
	var newEntry EntryObj
	c.BindJSON(&newEntry)
	CreateEntry(newEntry)
	c.Status(http.StatusOK)
}

func saveEntry(c *gin.Context) {
	var newEntry EntryObj
	c.BindJSON(&newEntry)
	if newEntry.DataNo == 0 {
		c.Status(http.StatusBadRequest)
		return
	}
	if saveErr := SaveEntry(newEntry); saveErr != nil {
		log.Printf("saveEntry %d: %v", newEntry.DataNo, saveErr)
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Status(http.StatusOK)
}

func createEntryProposal(c *gin.Context) {
	var newEntry EntryObj
	c.BindJSON(&newEntry)
	if newEntry.FlaschenFuellen == 0 && newEntry.FlaschenTuev == 0 && newEntry.GeraetePruefen == 0 && newEntry.GeraeteReinigen == 0 && newEntry.MaskenPruefen == 0 && newEntry.MaskenReinigen == 0 && newEntry.LaPruefen == 0 && newEntry.LaReinigen == 0 {
		c.Status(http.StatusBadRequest)
		return
	}
	CreateEntryProposal(newEntry)
	c.Status(http.StatusOK)
}

func deleteEntry(c *gin.Context) {
	var removeEntry EntryObj
	c.BindJSON(&removeEntry)
	DeleteEntry(removeEntry)
	c.Status(http.StatusOK)
}

func updateEntry(c *gin.Context) {
	var updateEntryObj EntryObj
	c.BindJSON(&updateEntryObj)
	if updateErr := UpdateEntry(updateEntryObj); updateErr != nil {
		log.Printf("updateEntry %d: %v", updateEntryObj.DataNo, updateErr)
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Status(http.StatusOK)
}

func updateEntryTree(c *gin.Context) {
	var updateEntryObjTree EntryObjTree
	c.BindJSON(&updateEntryObjTree)
	UpdateEntryTree(updateEntryObjTree)
	c.Status(http.StatusOK)
}

func createExtraEntry(c *gin.Context) {
	var extraEntry EntryObj
	c.BindJSON(&extraEntry)
	CreateExtraEntry(extraEntry)
	c.Status(http.StatusOK)
}

func createUser(c *gin.Context) {
	var person Person
	c.BindJSON(&person)
	success, dbErr := CreateUser(person)
	if dbErr != nil {
		log.Printf("createUser: %v", dbErr)
		c.Status(http.StatusInternalServerError)
		return
	}
	if success {
		c.Status(http.StatusOK)
	} else {
		c.Status(http.StatusBadRequest)
	}
}

func updateUser(c *gin.Context) {
	var person Person
	c.BindJSON(&person)
	success, dbErr := UpdateUser(person)
	if dbErr != nil {
		log.Printf("updateUser: %v", dbErr)
		c.Status(http.StatusInternalServerError)
		return
	}
	if success {
		c.Status(http.StatusOK)
	} else {
		c.Status(http.StatusBadRequest)
	}
}

func deleteUser(c *gin.Context) {
	var personDelete PersonDelete
	c.BindJSON(&personDelete)
	DeleteUser(personDelete)
	c.Status(http.StatusOK)
}

func updateCity(c *gin.Context) {
	var city UpdateCityObj
	c.BindJSON(&city)
	UpdateCity(city)
	c.Status(http.StatusOK)
}

func deleteCity(c *gin.Context) {
	var city City
	c.BindJSON(&city)
	DeleteCity(city)
	c.Status(http.StatusOK)
}

func createCity(c *gin.Context) {
	var city City
	c.BindJSON(&city)
	success, dbErr := CreateCity(city)
	if dbErr != nil {
		log.Printf("createCity: %v", dbErr)
		c.Status(http.StatusInternalServerError)
		return
	}
	if success {
		c.Status(http.StatusOK)
	} else {
		c.Status(http.StatusBadRequest)
	}
}

// requestedYear liest das Auswertungsjahr aus dem Query-Parameter "year".
// Ohne Angabe gilt das laufende Jahr - vorher stand das Jahr fest im Code und
// musste jaehrlich geaendert werden. Unplausible Werte werden verworfen statt
// an die PDF-Erzeugung durchgereicht.
func requestedYear(c *gin.Context) int {
	current := time.Now().Year()
	value, err := strconv.Atoi(c.Query("year"))
	if err != nil || value < 2000 || value > current+1 {
		return current
	}
	return value
}

func file(c *gin.Context) {
	pathZip, fileZip, fileErr := CreateCityPDFs(requestedYear(c))
	if fileErr != nil {
		log.Printf("file: %v", fileErr)
		c.Status(http.StatusInternalServerError)
		return
	}
	c.Writer.Header().Set("Content-Disposition", "attachment; filename="+fileZip)
	c.Header("Content-Language", fileZip)
	c.File(pathZip + fileZip)
}

// angemeldetePerson liest, was AuthRolle im Kontext abgelegt hat.
func angemeldetePerson(c *gin.Context) AuthPerson {
	person, _ := c.MustGet("person").(AuthPerson)
	return person
}

// antworteErsatzteil uebersetzt das Ergebnis in eine Antwort. Nur Eingabefehler
// gehen mit Text an die Oberflaeche, technische Fehler stehen im Log.
func antworteErsatzteil(c *gin.Context, vorgang string, ergebnis any, vorgangErr error) {
	var eingabeFehler EingabeFehler
	switch {
	case vorgangErr == nil && ergebnis == nil:
		c.Status(http.StatusOK)
	case vorgangErr == nil:
		c.JSON(http.StatusOK, ergebnis)
	case errors.As(vorgangErr, &eingabeFehler):
		c.JSON(http.StatusBadRequest, ResponseText{Reason: eingabeFehler.Grund})
	case errors.Is(vorgangErr, ErrKeinRecht):
		c.JSON(http.StatusForbidden, ResponseText{Reason: "Das ist der Eintrag eines anderen Gerätewarts."})
	case errors.Is(vorgangErr, ErrNichtGefunden):
		c.JSON(http.StatusNotFound, ResponseText{Reason: "Der Eintrag existiert nicht mehr."})
	default:
		log.Printf("%s: %v", vorgang, vorgangErr)
		c.Status(http.StatusInternalServerError)
	}
}

func ersatzteile(c *gin.Context) {
	teile, leseErr := GetErsatzteile()
	antworteErsatzteil(c, "ersatzteile", teile, leseErr)
}

func importErsatzteile(c *gin.Context) {
	// Dieselbe Grenze wie client_max_body_size im nginx.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 10<<20)
	datei, _, dateiErr := c.Request.FormFile("datei")
	if dateiErr != nil {
		antworteErsatzteil(c, "importErsatzteile", nil, EingabeFehler{Grund: "Die Datei fehlt oder ist größer als 10 MB."})
		return
	}
	defer datei.Close()
	ergebnis, importErr := ImportErsatzteile(datei, c.Query("vorschau") == "true")
	antworteErsatzteil(c, "importErsatzteile", ergebnis, importErr)
}

func ersatzteilVerbrauch(c *gin.Context) {
	eintraege, leseErr := GetErsatzteilVerbrauch(requestedYear(c))
	antworteErsatzteil(c, "ersatzteilVerbrauch", eintraege, leseErr)
}

func createErsatzteilVerbrauch(c *gin.Context) {
	var neu ErsatzteilVerbrauchNeu
	if c.BindJSON(&neu) != nil {
		return
	}
	antworteErsatzteil(c, "createErsatzteilVerbrauch", nil, CreateErsatzteilVerbrauch(neu, angemeldetePerson(c)))
}

func updateErsatzteilVerbrauch(c *gin.Context) {
	var update ErsatzteilVerbrauchUpdate
	if c.BindJSON(&update) != nil {
		return
	}
	antworteErsatzteil(c, "updateErsatzteilVerbrauch", nil, UpdateErsatzteilVerbrauch(update, angemeldetePerson(c)))
}

func deleteErsatzteilVerbrauch(c *gin.Context) {
	var eintrag ErsatzteilVerbrauchUpdate
	if c.BindJSON(&eintrag) != nil {
		return
	}
	antworteErsatzteil(c, "deleteErsatzteilVerbrauch", nil, DeleteErsatzteilVerbrauch(eintrag.VerbrauchNo, angemeldetePerson(c)))
}
