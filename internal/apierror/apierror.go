// Package apierror define el formato común de errores JSON de toda la API.
package apierror

import "github.com/gin-gonic/gin"

// Body es la envolvente estándar de cualquier error HTTP.
type Body struct {
	Error Detail `json:"error"`
}

// Detail contiene el código estable y el mensaje legible del error.
type Detail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Write responde con el esquema JSON común de error.
func Write(c *gin.Context, status int, code, message string) {
	c.JSON(status, Body{Error: Detail{Code: code, Message: message}})
}
