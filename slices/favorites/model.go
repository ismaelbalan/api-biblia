// Package favorites es el slice vertical de favoritos locales (temas y
// versículos) con persistencia atómica en un archivo JSON.
package favorites

import (
	"net/http"
	"strings"

	"api-biblia/slices/verses"
)

// Tipos de favorito.
const (
	TypeTopic = "topic"
	TypeVerse = "verse"
)

// Favorite es el registro guardado en disco y devuelto por la API.
type Favorite struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	CreatedAt string `json:"created_at"`

	// Solo type == "topic".
	TopicID   string `json:"topic_id,omitempty"`
	TopicName string `json:"topic_name,omitempty"`

	// Solo type == "verse".
	Book    string `json:"book,omitempty"`
	Chapter int    `json:"chapter,omitempty"`
	Verse   int    `json:"verse,omitempty"`
	Text    string `json:"text,omitempty"`
	Version string `json:"version,omitempty"`
}

// key devuelve la clave de unicidad definida en el plan:
// tema => (type, topic_id); versículo => (type, book, chapter, verse, version).
func (f Favorite) key() [5]any {
	if f.Type == TypeTopic {
		return [5]any{TypeTopic, f.TopicID, 0, 0, ""}
	}
	return [5]any{TypeVerse, f.Book, f.Chapter, f.Verse, f.Version}
}

// CreateRequest es el cuerpo de POST /api/v1/favorites.
type CreateRequest struct {
	Type    string `json:"type"`
	TopicID string `json:"topic_id"`
	Book    string `json:"book"`
	Chapter int    `json:"chapter"`
	Verse   int    `json:"verse"`
	Text    string `json:"text"`
	Version string `json:"version"`
}

// ValidationError describe un rechazo de entrada con su respuesta HTTP.
type ValidationError struct {
	Status  int
	Code    string
	Message string
}

func invalidInput(msg string) *ValidationError {
	return &ValidationError{http.StatusBadRequest, "INVALID_INPUT", msg}
}

// Build valida la solicitud y construye el favorito (sin id ni fecha).
func (r CreateRequest) Build() (Favorite, *ValidationError) {
	r.Type = strings.TrimSpace(r.Type)
	r.TopicID = strings.TrimSpace(r.TopicID)
	r.Book = strings.TrimSpace(r.Book)
	r.Text = strings.TrimSpace(r.Text)
	r.Version = strings.TrimSpace(r.Version)

	switch r.Type {
	case TypeTopic:
		if r.TopicID == "" {
			return Favorite{}, invalidInput("topic_id es obligatorio para type=topic.")
		}
		if r.Book != "" || r.Chapter != 0 || r.Verse != 0 || r.Text != "" || r.Version != "" {
			return Favorite{}, invalidInput("Un favorito de tema no admite campos de versículo.")
		}
		topic, ok := verses.LookupTopic(r.TopicID)
		if !ok {
			return Favorite{}, &ValidationError{http.StatusNotFound, "TOPIC_NOT_FOUND", "El tema solicitado no existe en el catálogo."}
		}
		return Favorite{Type: TypeTopic, TopicID: topic.ID, TopicName: topic.Name}, nil

	case TypeVerse:
		if r.TopicID != "" {
			return Favorite{}, invalidInput("Un favorito de versículo no admite topic_id.")
		}
		if r.Book == "" || r.Chapter < 1 || r.Verse < 1 || r.Text == "" {
			return Favorite{}, invalidInput("book, chapter (>=1), verse (>=1) y text son obligatorios para type=verse.")
		}
		if r.Version == "" {
			return Favorite{}, invalidInput("version es obligatoria para type=verse.")
		}
		version, ok := verses.ResolveVersion(r.Version, true)
		if !ok {
			return Favorite{}, &ValidationError{http.StatusBadRequest, "INVALID_VERSION", "El parámetro version debe ser rv1960 o nvi."}
		}
		return Favorite{Type: TypeVerse, Book: r.Book, Chapter: r.Chapter, Verse: r.Verse, Text: r.Text, Version: version}, nil
	}
	return Favorite{}, invalidInput(`type debe ser "topic" o "verse".`)
}
