package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"api-biblia/internal/apierror"
	"api-biblia/slices/favorites"
	"api-biblia/slices/verses"

	"github.com/gin-gonic/gin"
)

func newRouter(provider verses.Provider, favStore favorites.Store) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger())
	r.Use(gin.CustomRecovery(func(c *gin.Context, _ any) {
		apierror.Write(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Ocurrió un error interno del servidor.")
	}))
	r.NoRoute(func(c *gin.Context) {
		apierror.Write(c, http.StatusNotFound, "ROUTE_NOT_FOUND", "La ruta solicitada no existe.")
	})
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	api := r.Group("/api/v1")
	verses.RegisterRoutes(api, provider)
	favorites.RegisterRoutes(api, favStore)
	return r
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	timeoutSecs, err := strconv.Atoi(envOr("BIBLE_API_TIMEOUT_SECONDS", "10"))
	if err != nil || timeoutSecs <= 0 {
		timeoutSecs = 10
	}

	apiKey := os.Getenv("BIBLEVERSE_API_KEY")
	if apiKey == "" {
		log.Println("aviso: BIBLEVERSE_API_KEY no configurada; las consultas de versiculos responderan 502")
	}

	client := verses.NewBibleVerseClient(
		os.Getenv("BIBLEVERSE_API_BASE_URL"),
		apiKey,
		time.Duration(timeoutSecs)*time.Second,
	)

	favStore, err := favorites.NewFileStore(envOr("FAVORITES_FILE", "data/favorites.json"))
	if err != nil {
		log.Fatalf("error al cargar favoritos: %v", err)
	}

	router := newRouter(client, favStore)
	if err := router.Run(":" + envOr("PORT", "8080")); err != nil {
		log.Fatalf("error al iniciar el servidor: %v", err)
	}
}
