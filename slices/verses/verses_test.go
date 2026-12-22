package verses

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"api-biblia/internal/apierror"

	"github.com/gin-gonic/gin"
)

const testKey = "bva_sk_secreto_de_prueba"

func init() { gin.SetMode(gin.TestMode) }

// fakeProviderServer simula bibleverse-api.com. Responde con un texto
// distinto por versión para poder distinguir rv1960 de nvi.
func fakeProviderServer(t *testing.T, onRequest func(r *http.Request)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if onRequest != nil {
			onRequest(r)
		}
		// path: /v1/bibles/{id}/passages
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		bibleID := parts[2]
		topic := topicFromRef(r.URL.Query().Get("ref"))

		type verse struct {
			Verse int    `json:"verse"`
			Text  string `json:"text"`
		}
		type chapter struct {
			Chapter int     `json:"chapter"`
			Verses  []verse `json:"verses"`
		}
		type passage struct {
			Book     string    `json:"book"`
			Chapters []chapter `json:"chapters"`
		}
		var passages []passage
		for _, ref := range topic.Refs {
			passages = append(passages, passage{
				Book: ref.BookCode,
				Chapters: []chapter{{Chapter: ref.Chapter, Verses: []verse{
					{Verse: ref.Verse, Text: fmt.Sprintf("[%s] %s", bibleID, ref.QueryRef)},
				}}},
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"passages": passages, "attribution": "Atribucion " + bibleID})
	}))
}

func topicFromRef(ref string) Topic {
	for _, t := range catalog {
		if t.queryRefs() == ref {
			return t
		}
	}
	return Topic{}
}

func newTestRouter(p Provider) *gin.Engine {
	r := gin.New()
	RegisterRoutes(r.Group("/api/v1"), p)
	return r
}

func do(r http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

type stubProvider struct {
	err error
}

func (s stubProvider) Fetch(_ context.Context, topic Topic, version string) ([]Verse, string, error) {
	if s.err != nil {
		return nil, "", s.err
	}
	out := []Verse{}
	for _, ref := range topic.Refs {
		out = append(out, Verse{Book: ref.Book, Chapter: ref.Chapter, Verse: ref.Verse, Text: "texto", Version: version})
	}
	return out, "attr", nil
}

// Caso 1: listado de temas.
func TestListTopics(t *testing.T) {
	w := do(newTestRouter(stubProvider{}), "/api/v1/topics")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var body struct {
		Topics []TopicSummary `json:"topics"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	want := []string{"soul", "election", "baptism", "holy-supper", "clothing"}
	if len(body.Topics) != len(want) {
		t.Fatalf("temas = %d, quiero %d", len(body.Topics), len(want))
	}
	for i, id := range want {
		if body.Topics[i].ID != id || body.Topics[i].Name == "" {
			t.Errorf("tema %d = %+v, quiero id %q", i, body.Topics[i], id)
		}
	}
}

// Casos 2 y 3: los 5 temas, rv1960 por defecto y nvi con mismas referencias.
func TestVersesDefaultAndNVI(t *testing.T) {
	srv := fakeProviderServer(t, nil)
	defer srv.Close()
	router := newTestRouter(NewBibleVerseClient(srv.URL, testKey, 2*time.Second))

	for _, topic := range catalog {
		get := func(path string) TopicVersesResponse {
			w := do(router, path)
			if w.Code != http.StatusOK {
				t.Fatalf("%s: status = %d body=%s", path, w.Code, w.Body)
			}
			var r TopicVersesResponse
			if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
				t.Fatal(err)
			}
			return r
		}
		def := get("/api/v1/topics/" + topic.ID + "/verses")
		nvi := get("/api/v1/topics/" + topic.ID + "/verses?version=nvi")

		if def.Version != VersionRV1960 || nvi.Version != VersionNVI {
			t.Errorf("%s: versiones %q/%q", topic.ID, def.Version, nvi.Version)
		}
		if len(def.Verses) != len(topic.Refs) || len(nvi.Verses) != len(topic.Refs) {
			t.Fatalf("%s: cantidad de versiculos incorrecta", topic.ID)
		}
		for i, v := range def.Verses {
			n := nvi.Verses[i]
			if v.Book != n.Book || v.Chapter != n.Chapter || v.Verse != n.Verse {
				t.Errorf("%s[%d]: referencias distintas %+v vs %+v", topic.ID, i, v, n)
			}
			if v.Text == "" || v.Version != VersionRV1960 || n.Version != VersionNVI {
				t.Errorf("%s[%d]: campos incorrectos %+v / %+v", topic.ID, i, v, n)
			}
			if !strings.Contains(v.Text, "spanishrvr1960") || !strings.Contains(n.Text, "spanishnvi") {
				t.Errorf("%s[%d]: texto no proviene de la version esperada", topic.ID, i)
			}
		}
	}
}

// Caso 4: versión inválida.
func TestInvalidVersion(t *testing.T) {
	router := newTestRouter(stubProvider{})
	for _, q := range []string{"?version=kjv", "?version=", "?version=NVI"} {
		w := do(router, "/api/v1/topics/soul/verses"+q)
		assertError(t, w, http.StatusBadRequest, "INVALID_VERSION")
	}
}

// Caso 5: tema inexistente.
func TestTopicNotFound(t *testing.T) {
	w := do(newTestRouter(stubProvider{}), "/api/v1/topics/inexistente/verses")
	assertError(t, w, http.StatusNotFound, "TOPIC_NOT_FOUND")
}

// Caso 6: fallos del proveedor => 502 sin filtrar la API key.
func TestProviderFailures(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"http 500": func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) },
		"http 401": func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) },
		"http 429": func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) },
		"json corrupto": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("{no es json"))
		},
		"versiculos faltantes": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"passages":[]}`))
		},
		"texto vacio": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"passages":[{"book":"GEN","chapters":[{"chapter":2,"verses":[{"verse":7,"text":"  "}]}]}]}`))
		},
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(h)
			defer srv.Close()
			w := do(newTestRouter(NewBibleVerseClient(srv.URL, testKey, 2*time.Second)), "/api/v1/topics/soul/verses")
			assertError(t, w, http.StatusBadGateway, "PROVIDER_ERROR")
			if strings.Contains(w.Body.String(), testKey) {
				t.Error("la respuesta filtra la API key")
			}
		})
	}
}

func TestProviderUnreachableIs502(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // puerto cerrado
	w := do(newTestRouter(NewBibleVerseClient(url, testKey, time.Second)), "/api/v1/topics/soul/verses")
	assertError(t, w, http.StatusBadGateway, "PROVIDER_ERROR")
	if strings.Contains(w.Body.String(), testKey) {
		t.Error("la respuesta filtra la API key")
	}
}

// Caso 7: timeout => 504.
func TestProviderTimeout(t *testing.T) {
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	defer close(done)

	w := do(newTestRouter(NewBibleVerseClient(srv.URL, testKey, 100*time.Millisecond)), "/api/v1/topics/soul/verses")
	assertError(t, w, http.StatusGatewayTimeout, "PROVIDER_TIMEOUT")
}

// Caso 8: contrato del cliente (header, ruta, ref) y API key ausente.
func TestClientRequestContract(t *testing.T) {
	var gotAuth, gotPath, gotRef string
	srv := fakeProviderServer(t, func(r *http.Request) {
		gotAuth, gotPath, gotRef = r.Header.Get("Authorization"), r.URL.Path, r.URL.Query().Get("ref")
	})
	defer srv.Close()
	client := NewBibleVerseClient(srv.URL, testKey, time.Second)
	topic, _ := LookupTopic("holy-supper")

	for version, id := range map[string]string{VersionRV1960: "spanishrvr1960", VersionNVI: "spanishnvi"} {
		if _, _, err := client.Fetch(context.Background(), topic, version); err != nil {
			t.Fatal(err)
		}
		if gotAuth != "Bearer "+testKey {
			t.Errorf("Authorization = %q", gotAuth)
		}
		if gotPath != "/v1/bibles/"+id+"/passages" {
			t.Errorf("path = %q", gotPath)
		}
		if gotRef != "Luke 22:19; 1 Corinthians 11:24; 1 Corinthians 11:25" {
			t.Errorf("ref = %q", gotRef)
		}
	}
}

func TestMissingAPIKeyIs502(t *testing.T) {
	called := false
	srv := fakeProviderServer(t, func(*http.Request) { called = true })
	defer srv.Close()
	w := do(newTestRouter(NewBibleVerseClient(srv.URL, "", time.Second)), "/api/v1/topics/soul/verses")
	assertError(t, w, http.StatusBadGateway, "PROVIDER_ERROR")
	if called {
		t.Error("no debe llamar al proveedor sin API key")
	}
}

func assertError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, quiero %d (body=%s)", w.Code, status, w.Body)
	}
	var body apierror.Body
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("cuerpo no es JSON de error: %v", err)
	}
	if body.Error.Code != code || body.Error.Message == "" {
		t.Errorf("error = %+v, quiero code %q con mensaje", body.Error, code)
	}
}
