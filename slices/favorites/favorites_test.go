package favorites

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"api-biblia/internal/apierror"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

func newStore(t *testing.T) (*FileStore, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data", "favorites.json")
	s, err := NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	return s, path
}

func routerFor(s Store) *gin.Engine {
	r := gin.New()
	RegisterRoutes(r.Group("/api/v1"), s)
	return r
}

func call(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

type favResp struct {
	Favorite Favorite `json:"favorite"`
}

type listResp struct {
	Favorites []Favorite `json:"favorites"`
}

func decodeJSON[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("JSON invalido: %v (%s)", err, w.Body)
	}
	return v
}

const verseRV = `{"type":"verse","book":"Lucas","chapter":22,"verse":19,"text":"Y tomó el pan...","version":"rv1960"}`
const verseNVI = `{"type":"verse","book":"Lucas","chapter":22,"verse":19,"text":"También tomó pan...","version":"nvi"}`
const topicHS = `{"type":"topic","topic_id":"holy-supper"}`

func assertError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status = %d, quiero %d (%s)", w.Code, status, w.Body)
	}
	body := decodeJSON[apierror.Body](t, w)
	if body.Error.Code != code || body.Error.Message == "" {
		t.Errorf("error = %+v, quiero code %q", body.Error, code)
	}
}

// Caso 1: arranque vacío sin archivo.
func TestStartsEmptyWhenFileMissing(t *testing.T) {
	s, path := newStore(t)
	w := call(routerFor(s), "GET", "/api/v1/favorites", "")
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"favorites":[]}` {
		t.Fatalf("status=%d body=%s", w.Code, w.Body)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Error("no debe crear el archivo hasta la primera escritura")
	}
}

// Caso 2: crear favorito de tema.
func TestCreateTopicFavorite(t *testing.T) {
	s, _ := newStore(t)
	w := call(routerFor(s), "POST", "/api/v1/favorites", topicHS)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d (%s)", w.Code, w.Body)
	}
	f := decodeJSON[favResp](t, w).Favorite
	if !strings.HasPrefix(f.ID, "fav_") || f.Type != TypeTopic || f.TopicID != "holy-supper" ||
		f.TopicName != "Santa Cena" || f.CreatedAt == "" {
		t.Errorf("favorito inesperado: %+v", f)
	}
}

// Caso 3: crear favorito de versículo.
func TestCreateVerseFavorite(t *testing.T) {
	s, _ := newStore(t)
	w := call(routerFor(s), "POST", "/api/v1/favorites", verseRV)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d (%s)", w.Code, w.Body)
	}
	f := decodeJSON[favResp](t, w).Favorite
	if f.Type != TypeVerse || f.Book != "Lucas" || f.Chapter != 22 || f.Verse != 19 ||
		f.Text != "Y tomó el pan..." || f.Version != "rv1960" {
		t.Errorf("favorito inesperado: %+v", f)
	}
}

// Caso 4: misma referencia en dos versiones = 2 favoritos.
func TestSameReferenceTwoVersions(t *testing.T) {
	s, _ := newStore(t)
	r := routerFor(s)
	for _, body := range []string{verseRV, verseNVI} {
		if w := call(r, "POST", "/api/v1/favorites", body); w.Code != http.StatusCreated {
			t.Fatalf("status = %d (%s)", w.Code, w.Body)
		}
	}
	list := decodeJSON[listResp](t, call(r, "GET", "/api/v1/favorites", ""))
	if len(list.Favorites) != 2 || list.Favorites[0].ID == list.Favorites[1].ID {
		t.Fatalf("lista = %+v", list.Favorites)
	}
}

// Caso 5: duplicados idempotentes, sin segundo registro ni escritura.
func TestDuplicatesAreIdempotent(t *testing.T) {
	s, path := newStore(t)
	r := routerFor(s)
	for _, body := range []string{topicHS, verseRV} {
		first := decodeJSON[favResp](t, call(r, "POST", "/api/v1/favorites", body)).Favorite
		before, _ := os.ReadFile(path)

		w := call(r, "POST", "/api/v1/favorites", body)
		if w.Code != http.StatusOK {
			t.Fatalf("duplicado: status = %d, quiero 200", w.Code)
		}
		if again := decodeJSON[favResp](t, w).Favorite; again.ID != first.ID {
			t.Errorf("id distinto en duplicado: %s vs %s", again.ID, first.ID)
		}
		after, _ := os.ReadFile(path)
		if !bytes.Equal(before, after) {
			t.Error("un duplicado no debe reescribir el archivo")
		}
	}
	if n := len(s.List()); n != 2 {
		t.Errorf("registros = %d, quiero 2", n)
	}
}

// Caso 6: persistencia tras reinicio.
func TestPersistsAcrossRestart(t *testing.T) {
	s, path := newStore(t)
	r := routerFor(s)
	call(r, "POST", "/api/v1/favorites", topicHS)
	call(r, "POST", "/api/v1/favorites", verseNVI)
	want := s.List()

	reopened, err := NewFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got := decodeJSON[listResp](t, call(routerFor(reopened), "GET", "/api/v1/favorites", "")).Favorites
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("tras reinicio: %+v, quiero %+v", got, want)
	}
}

// Caso 8: eliminar por id.
func TestDelete(t *testing.T) {
	s, path := newStore(t)
	r := routerFor(s)
	f := decodeJSON[favResp](t, call(r, "POST", "/api/v1/favorites", topicHS)).Favorite

	w := call(r, "DELETE", "/api/v1/favorites/"+f.ID, "")
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("status=%d body=%q", w.Code, w.Body)
	}
	if n := len(s.List()); n != 0 {
		t.Errorf("quedan %d favoritos", n)
	}
	reopened, _ := NewFileStore(path)
	if n := len(reopened.List()); n != 0 {
		t.Errorf("el archivo aún tiene %d favoritos", n)
	}
	assertError(t, call(r, "DELETE", "/api/v1/favorites/"+f.ID, ""), http.StatusNotFound, "FAVORITE_NOT_FOUND")
}

// Caso 9: validaciones de entrada.
func TestInputValidation(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		status int
		code   string
	}{
		{"json malformado", `{"type":`, 400, "INVALID_INPUT"},
		{"cuerpo vacio", ``, 400, "INVALID_INPUT"},
		{"campo desconocido", `{"type":"topic","topic_id":"soul","extra":1}`, 400, "INVALID_INPUT"},
		{"objetos encadenados", topicHS + topicHS, 400, "INVALID_INPUT"},
		{"tipo incorrecto de dato", `{"type":"verse","chapter":"uno"}`, 400, "INVALID_INPUT"},
		{"type invalido", `{"type":"otro"}`, 400, "INVALID_INPUT"},
		{"type ausente", `{}`, 400, "INVALID_INPUT"},
		{"topic_id vacio", `{"type":"topic","topic_id":"  "}`, 400, "INVALID_INPUT"},
		{"topic_id inexistente", `{"type":"topic","topic_id":"nope"}`, 404, "TOPIC_NOT_FOUND"},
		{"tema con campos de versiculo", `{"type":"topic","topic_id":"soul","book":"Lucas"}`, 400, "INVALID_INPUT"},
		{"versiculo sin book", `{"type":"verse","chapter":1,"verse":1,"text":"x","version":"nvi"}`, 400, "INVALID_INPUT"},
		{"versiculo chapter 0", `{"type":"verse","book":"Lucas","chapter":0,"verse":1,"text":"x","version":"nvi"}`, 400, "INVALID_INPUT"},
		{"versiculo verse negativo", `{"type":"verse","book":"Lucas","chapter":1,"verse":-1,"text":"x","version":"nvi"}`, 400, "INVALID_INPUT"},
		{"versiculo sin text", `{"type":"verse","book":"Lucas","chapter":1,"verse":1,"text":" ","version":"nvi"}`, 400, "INVALID_INPUT"},
		{"versiculo sin version", `{"type":"verse","book":"Lucas","chapter":1,"verse":1,"text":"x"}`, 400, "INVALID_INPUT"},
		{"version invalida", `{"type":"verse","book":"Lucas","chapter":1,"verse":1,"text":"x","version":"kjv"}`, 400, "INVALID_VERSION"},
		{"versiculo con topic_id", `{"type":"verse","topic_id":"soul","book":"Lucas","chapter":1,"verse":1,"text":"x","version":"nvi"}`, 400, "INVALID_INPUT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, path := newStore(t)
			assertError(t, call(routerFor(s), "POST", "/api/v1/favorites", tc.body), tc.status, tc.code)
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Error("una entrada inválida no debe escribir en disco")
			}
		})
	}
}

// Caso 10: fallo de escritura => 500/507 y favoritos previos intactos.
func TestWriteFailurePreservesPreviousFavorites(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"error general de E/S", errors.New("disco roto"), 500, "STORAGE_ERROR"},
		{"disco lleno", fmt.Errorf("write: %w", syscall.ENOSPC), 507, "STORAGE_FULL"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, path := newStore(t)
			r := routerFor(s)
			prev := decodeJSON[favResp](t, call(r, "POST", "/api/v1/favorites", topicHS)).Favorite
			fileBefore, _ := os.ReadFile(path)

			s.write = func(string, []byte) error { return tc.err }

			assertError(t, call(r, "POST", "/api/v1/favorites", verseRV), tc.status, tc.code)
			assertError(t, call(r, "DELETE", "/api/v1/favorites/"+prev.ID, ""), tc.status, tc.code)

			got := decodeJSON[listResp](t, call(r, "GET", "/api/v1/favorites", "")).Favorites
			if len(got) != 1 || got[0] != prev {
				t.Errorf("memoria cambió: %+v", got)
			}
			fileAfter, _ := os.ReadFile(path)
			if !bytes.Equal(fileBefore, fileAfter) {
				t.Error("el archivo en disco cambió tras un fallo de escritura")
			}
		})
	}
}

// Escritura real fallida: el padre es un archivo, no un directorio.
func TestRealWriteFailureReturns500(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	s, err := NewFileStore(filepath.Join(blocker, "favorites.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Tras arrancar, "blocker" pasa a ser un archivo: MkdirAll/CreateTemp fallan.
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	assertError(t, call(routerFor(s), "POST", "/api/v1/favorites", topicHS), http.StatusInternalServerError, "STORAGE_ERROR")
	if n := len(s.List()); n != 0 {
		t.Errorf("no debe quedar el favorito en memoria (%d)", n)
	}
}

func TestAtomicWriteLeavesNoTempFiles(t *testing.T) {
	s, path := newStore(t)
	r := routerFor(s)
	call(r, "POST", "/api/v1/favorites", topicHS)
	call(r, "POST", "/api/v1/favorites", verseRV)

	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("archivo temporal residual: %s", e.Name())
		}
	}
}

func TestCorruptFileFailsStartup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "favorites.json")
	if err := os.WriteFile(path, []byte("{no es json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileStore(path); err == nil {
		t.Fatal("debe fallar con JSON corrupto en lugar de sobrescribirlo")
	}
	if data, _ := os.ReadFile(path); string(data) != "{no es json" {
		t.Error("el archivo corrupto no debe modificarse")
	}
}
