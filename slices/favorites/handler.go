package favorites

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"api-biblia/internal/apierror"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes monta las rutas del slice en el grupo dado (p. ej. /api/v1).
// Este slice nunca consulta a bibleverse-api.com.
func RegisterRoutes(rg *gin.RouterGroup, store Store) {
	rg.GET("/favorites", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"favorites": store.List()})
	})

	rg.POST("/favorites", func(c *gin.Context) {
		var req CreateRequest
		dec := json.NewDecoder(c.Request.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			apierror.Write(c, http.StatusBadRequest, "INVALID_INPUT", "El cuerpo debe ser un JSON válido con los campos documentados.")
			return
		}
		if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			apierror.Write(c, http.StatusBadRequest, "INVALID_INPUT", "El cuerpo debe contener un único objeto JSON.")
			return
		}

		fav, verr := req.Build()
		if verr != nil {
			apierror.Write(c, verr.Status, verr.Code, verr.Message)
			return
		}

		saved, created, err := store.Add(fav)
		if err != nil {
			writeStorageError(c, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		c.JSON(status, gin.H{"favorite": saved})
	})

	rg.DELETE("/favorites/:id", func(c *gin.Context) {
		if err := store.Delete(c.Param("id")); err != nil {
			if errors.Is(err, ErrFavoriteNotFound) {
				apierror.Write(c, http.StatusNotFound, "FAVORITE_NOT_FOUND", "El favorito solicitado no existe.")
				return
			}
			writeStorageError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	})
}

func writeStorageError(c *gin.Context, err error) {
	if errors.Is(err, ErrStorageFull) {
		apierror.Write(c, http.StatusInsufficientStorage, "STORAGE_FULL", "No hay espacio en disco para guardar los favoritos. Los favoritos previos se conservan.")
		return
	}
	apierror.Write(c, http.StatusInternalServerError, "STORAGE_ERROR", "No se pudo escribir el archivo local de favoritos. Los favoritos previos se conservan.")
}
