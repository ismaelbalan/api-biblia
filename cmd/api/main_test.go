package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"api-biblia/internal/apierror"
	"api-biblia/slices/favorites"
	"api-biblia/slices/verses"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

type dummyProvider struct{}

func (dummyProvider) Fetch(_ context.Context, _ verses.Topic, _ string) ([]verses.Verse, string, error) {
	return nil, "", nil
}

// failingProvider simula Bible API caída.
type failingProvider struct{}

func (failingProvider) Fetch(_ context.Context, _ verses.Topic, _ string) ([]verses.Verse, string, error) {
	return nil, "", verses.ErrProviderFailed
}

func testStore(t *testing.T) *favorites.FileStore {
	t.Helper()
	s, err := favorites.NewFileStore(filepath.Join(t.TempDir(), "favorites.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRouterHealth(t *testing.T) {
	r := newRouter(dummyProvider{}, testStore(t))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, quiero 200", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"status":"ok"`) {
		t.Errorf("body inesperado: %s", w.Body)
	}
}

func TestRouterNoRouteUsesCommonErrorFormat(t *testing.T) {
	r := newRouter(dummyProvider{}, testStore(t))
	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/nope"},
		{http.MethodGet, "/api/v1/topics/soul"},
		{http.MethodPost, "/api/v1/topics"},
		{http.MethodPut, "/api/v1/favorites"},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			assertCommonError(t, w, http.StatusNotFound, "ROUTE_NOT_FOUND")
		})
	}
}

func TestRouterPanicRecoveryUsesCommonErrorFormat(t *testing.T) {
	r := newRouter(dummyProvider{}, testStore(t))
	r.GET("/api/v1/boom", func(c *gin.Context) {
		panic("fallo inesperado")
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/boom", nil))
	assertCommonError(t, w, http.StatusInternalServerError, "INTERNAL_ERROR")
}

// Favoritos funcionan aunque Bible API esté caída.
func TestFavoritesWorkWhenProviderIsDown(t *testing.T) {
	r := newRouter(failingProvider{}, testStore(t))
	do := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewBufferString(body)))
		return w
	}

	// Confirma que el proveedor sí está caído para versículos.
	assertCommonError(t, do("GET", "/api/v1/topics/soul/verses", ""), http.StatusBadGateway, "PROVIDER_ERROR")

	w := do("POST", "/api/v1/favorites", `{"type":"topic","topic_id":"soul"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("crear: status = %d (%s)", w.Code, w.Body)
	}
	var created struct {
		Favorite favorites.Favorite `json:"favorite"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	w = do("GET", "/api/v1/favorites", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), created.Favorite.ID) {
		t.Fatalf("listar: status = %d (%s)", w.Code, w.Body)
	}
	if w = do("DELETE", "/api/v1/favorites/"+created.Favorite.ID, ""); w.Code != http.StatusNoContent {
		t.Fatalf("eliminar: status = %d", w.Code)
	}
}

func assertCommonError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, quiero %d (body=%s)", w.Code, status, w.Body)
	}
	if ctype := w.Header().Get("Content-Type"); !strings.HasPrefix(ctype, "application/json") {
		t.Fatalf("Content-Type = %q, quiero application/json", ctype)
	}
	var body apierror.Body
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("cuerpo no es JSON valido: %v (body=%s)", err, w.Body)
	}
	if body.Error.Code != code || body.Error.Message == "" {
		t.Errorf("error = %+v, quiero code %q con mensaje", body.Error, code)
	}
}
