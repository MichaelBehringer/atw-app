package middleware

import (
	. "ffAPI/controller"
	. "ffAPI/models"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
)

func AuthUser() gin.HandlerFunc {
	return func(c *gin.Context) {
		isAllowed, claims := ExtractToken(c)
		if claims == nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, ResponseText{Reason: "kein token"})
			return
		}
		if isAllowed {
			c.Next()
		} else {
			c.AbortWithStatus(http.StatusMethodNotAllowed)
			return
		}
	}
}

// AuthRolle laesst nur Personen mit einer der angegebenen Funktionen durch und
// legt die Person unter "person" im Kontext ab. Gehoert hinter AuthUser.
//
// Bewusst 403 und nicht 405: 405 wertet die Oberflaeche als abgelaufene
// Sitzung und meldet den Nutzer ab.
func AuthRolle(funktionen ...int) gin.HandlerFunc {
	return func(c *gin.Context) {
		person := CheckToken(c)
		if person.PersNo == 0 || !slices.Contains(funktionen, person.FunctionNo) {
			c.AbortWithStatusJSON(http.StatusForbidden, ResponseText{Reason: "keine Berechtigung"})
			return
		}
		c.Set("person", person)
		c.Next()
	}
}
