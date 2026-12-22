package verses

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(c *gin.Context, status int, code, message string) {
	c.JSON(status, errorBody{Error: errorDetail{Code: code, Message: message}})
}

// RegisterRoutes monta las rutas del slice en el grupo dado (p. ej. /api/v1).
func RegisterRoutes(rg *gin.RouterGroup, provider Provider) {
	rg.GET("/topics", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"topics": ListTopics()})
	})

	rg.GET("/topics/:topicId/verses", func(c *gin.Context) {
		topic, ok := LookupTopic(c.Param("topicId"))
		if !ok {
			writeError(c, http.StatusNotFound, "TOPIC_NOT_FOUND", "El tema solicitado no existe en el catálogo.")
			return
		}

		raw, provided := c.GetQuery("version")
		version, ok := ResolveVersion(raw, provided)
		if !ok {
			writeError(c, http.StatusBadRequest, "INVALID_VERSION", "El parámetro version debe ser rv1960 o nvi.")
			return
		}

		list, attribution, err := provider.Fetch(c.Request.Context(), topic, version)
		if err != nil {
			switch {
			case errors.Is(err, ErrProviderTimeout):
				writeError(c, http.StatusGatewayTimeout, "PROVIDER_TIMEOUT", "El proveedor de versículos no respondió a tiempo.")
			default:
				writeError(c, http.StatusBadGateway, "PROVIDER_ERROR", "No se pudo obtener los versículos del proveedor.")
			}
			return
		}

		c.JSON(http.StatusOK, TopicVersesResponse{
			Topic:       topic.summary(),
			Version:     version,
			Verses:      list,
			Attribution: attribution,
		})
	})
}
