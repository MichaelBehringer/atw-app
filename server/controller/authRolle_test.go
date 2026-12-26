package controller_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"ffAPI/controller"
	"ffAPI/middleware"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestAuthRolle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("ATW_JWT_SECRET", "test")
	token, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user": "max"}).SignedString([]byte("test"))

	for _, fall := range []struct {
		name     string
		header   string
		funktion int
		erwartet int
	}{
		{"Admin", "Bearer " + token, 2, http.StatusOK},
		{"Gerätewart", "Bearer " + token, 1, http.StatusForbidden},
		{"Extern", "Bearer " + token, 3, http.StatusForbidden},
		{"gelöschter Benutzer", "Bearer " + token, 0, http.StatusForbidden},
		{"ohne Token", "", 0, http.StatusBadRequest},
		{"falsches Token", "Bearer abc", 0, http.StatusMethodNotAllowed},
	} {
		t.Run(fall.name, func(t *testing.T) {
			mockDB, mock, mockErr := sqlmock.New()
			if mockErr != nil {
				t.Fatal(mockErr)
			}
			defer mockDB.Close()
			defer controller.SetzeTestDB(mockDB)()
			rows := sqlmock.NewRows([]string{"name", "pers", "funktion"})
			if fall.funktion != 0 {
				rows.AddRow("Max Muster", 7, fall.funktion)
			}
			mock.ExpectQuery("FROM pers").WithArgs("max").WillReturnRows(rows)

			router := gin.New()
			router.GET("/file", middleware.AuthUser(), middleware.AuthRolle(controller.FunktionAdmin), func(c *gin.Context) { c.Status(http.StatusOK) })
			req := httptest.NewRequest(http.MethodGet, "/file", nil)
			if fall.header != "" {
				req.Header.Set("Authorization", fall.header)
			}
			antwort := httptest.NewRecorder()
			router.ServeHTTP(antwort, req)
			if antwort.Code != fall.erwartet {
				t.Errorf("Status %d, erwartet %d", antwort.Code, fall.erwartet)
			}
		})
	}
}
