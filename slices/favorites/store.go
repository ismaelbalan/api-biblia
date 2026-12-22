package favorites

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// Errores centinela que el handler traduce a 404, 500 y 507.
var (
	ErrFavoriteNotFound = errors.New("favorites: favorito no encontrado")
	ErrStorageWrite     = errors.New("favorites: fallo de escritura local")
	ErrStorageFull      = errors.New("favorites: sin espacio en disco")
)

// Store es la lista local de favoritos.
type Store interface {
	List() []Favorite
	// Add guarda el favorito; si ya existe devuelve el existente con created=false.
	Add(f Favorite) (saved Favorite, created bool, err error)
	Delete(id string) error
}

type fileDoc struct {
	Favorites []Favorite `json:"favorites"`
}

// FileStore implementa Store con un único archivo JSON y escritura atómica.
type FileStore struct {
	mu    sync.Mutex
	path  string
	items []Favorite
	write func(path string, data []byte) error // inyectable en tests
}

// NewFileStore carga el archivo (vacío si no existe). Si existe pero está
// corrupto devuelve error para no sobrescribir datos dañados en silencio.
func NewFileStore(path string) (*FileStore, error) {
	s := &FileStore{path: path, items: []Favorite{}, write: atomicWrite}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("favorites: no se pudo leer %s: %w", path, err)
	}
	var doc fileDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("favorites: %s contiene JSON invalido: %w", path, err)
	}
	if doc.Favorites != nil {
		s.items = doc.Favorites
	}
	return s, nil
}

// List devuelve una copia de la lista en orden de creación (nunca nil).
func (s *FileStore) List() []Favorite {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Favorite, len(s.items))
	copy(out, s.items)
	return out
}

// Add es idempotente: un duplicado no crea registro ni escribe en disco.
func (s *FileStore) Add(f Favorite) (Favorite, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.items {
		if existing.key() == f.key() {
			return existing, false, nil
		}
	}

	id, err := newID()
	if err != nil {
		return Favorite{}, false, fmt.Errorf("%w: %v", ErrStorageWrite, err)
	}
	f.ID = id
	f.CreatedAt = time.Now().UTC().Format(time.RFC3339)

	next := make([]Favorite, len(s.items), len(s.items)+1)
	copy(next, s.items)
	next = append(next, f)
	if err := s.persist(next); err != nil {
		return Favorite{}, false, err
	}
	s.items = next
	return f, true, nil
}

// Delete elimina por id; si la escritura falla, el estado previo se conserva.
func (s *FileStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := -1
	for i, f := range s.items {
		if f.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrFavoriteNotFound
	}
	next := make([]Favorite, 0, len(s.items)-1)
	next = append(next, s.items[:idx]...)
	next = append(next, s.items[idx+1:]...)
	if err := s.persist(next); err != nil {
		return err
	}
	s.items = next
	return nil
}

// persist serializa y escribe; no toca s.items (lo hace el llamador si hay éxito).
func (s *FileStore) persist(next []Favorite) error {
	data, err := json.MarshalIndent(fileDoc{Favorites: next}, "", "  ")
	if err != nil {
		return fmt.Errorf("%w: %v", ErrStorageWrite, err)
	}
	if err := s.write(s.path, data); err != nil {
		if errors.Is(err, syscall.ENOSPC) {
			return fmt.Errorf("%w: %v", ErrStorageFull, err)
		}
		return fmt.Errorf("%w: %v", ErrStorageWrite, err)
	}
	return nil
}

// atomicWrite escribe a un temporal en el mismo directorio y hace rename.
func atomicWrite(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".favorites-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func newID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "fav_" + hex.EncodeToString(b), nil
}
