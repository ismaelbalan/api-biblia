package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"api-biblia/slices/verses"

	"github.com/gin-gonic/gin"
)

func newRouter(provider verses.Provider) *gin.Engine {
	r := gin.Default()
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	verses.RegisterRoutes(r.Group("/api/v1"), provider)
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

	router := newRouter(client)
	if err := router.Run(":" + envOr("PORT", "8080")); err != nil {
		log.Fatalf("error al iniciar el servidor: %v", err)
	}
}
