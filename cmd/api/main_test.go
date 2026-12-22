package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-biblia/internal/apierror"
	"api-biblia/slices/verses"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

type dummyProvider struct{}

func (dummyProvider) Fetch(_ context.Context, _ verses.Topic, _ string) ([]verses.Verse, string, error) {
	return nil, "", nil
}

func TestRouterHealth(t *testing.T) {
	r := newRouter(dummyProvider{})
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
	r := newRouter(dummyProvider{})
	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/nope"},
		{http.MethodGet, "/api/v1/topics/soul"},
		{http.MethodPost, "/api/v1/topics"},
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
	r := newRouter(dummyProvider{})
	r.GET("/api/v1/boom", func(c *gin.Context) {
		panic("fallo inesperado")
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/boom", nil))
	assertCommonError(t, w, http.StatusInternalServerError, "INTERNAL_ERROR")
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
