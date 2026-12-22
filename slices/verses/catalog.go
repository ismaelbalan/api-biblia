// Package verses es el slice vertical de consulta de versículos por tema.
// Contiene catálogo, cliente del proveedor, handler HTTP y tests.
package verses

import "strings"

// Versiones soportadas por la API.
const (
	VersionRV1960 = "rv1960"
	VersionNVI    = "nvi"
)

// providerBibleIDs mapea nuestra versión al bibleId de bibleverse-api.com.
var providerBibleIDs = map[string]string{
	VersionRV1960: "spanishrvr1960",
	VersionNVI:    "spanishnvi",
}

// VerseRef es una referencia del catálogo.
type VerseRef struct {
	Book     string // nombre canónico en español
	Chapter  int
	Verse    int
	BookCode string // código USFM del proveedor (GEN, PSA, ...)
	QueryRef string // referencia enviada al proveedor
}

// Topic es un tema del catálogo con sus referencias.
type Topic struct {
	ID   string
	Name string
	Refs []VerseRef
}

// TopicSummary es la vista pública de un tema.
type TopicSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Verse es un versículo devuelto por la API.
type Verse struct {
	Book    string `json:"book"`
	Chapter int    `json:"chapter"`
	Verse   int    `json:"verse"`
	Text    string `json:"text"`
	Version string `json:"version"`
}

// TopicVersesResponse es el cuerpo de GET /api/v1/topics/:topicId/verses.
type TopicVersesResponse struct {
	Topic       TopicSummary `json:"topic"`
	Version     string       `json:"version"`
	Verses      []Verse      `json:"verses"`
	Attribution string       `json:"attribution,omitempty"`
}

var catalog = []Topic{
	{ID: "soul", Name: "Alma", Refs: []VerseRef{
		{"Génesis", 2, 7, "GEN", "Genesis 2:7"},
		{"Salmos", 42, 1, "PSA", "Psalm 42:1"},
		{"Mateo", 10, 28, "MAT", "Matthew 10:28"},
	}},
	{ID: "election", Name: "Elección", Refs: []VerseRef{
		{"Efesios", 1, 4, "EPH", "Ephesians 1:4"},
		{"Romanos", 8, 29, "ROM", "Romans 8:29"},
		{"1 Pedro", 2, 9, "1PE", "1 Peter 2:9"},
	}},
	{ID: "baptism", Name: "Bautismo", Refs: []VerseRef{
		{"Mateo", 28, 19, "MAT", "Matthew 28:19"},
		{"Romanos", 6, 4, "ROM", "Romans 6:4"},
		{"Hechos", 2, 38, "ACT", "Acts 2:38"},
	}},
	{ID: "holy-supper", Name: "Santa Cena", Refs: []VerseRef{
		{"Lucas", 22, 19, "LUK", "Luke 22:19"},
		{"1 Corintios", 11, 24, "1CO", "1 Corinthians 11:24"},
		{"1 Corintios", 11, 25, "1CO", "1 Corinthians 11:25"},
	}},
	{ID: "clothing", Name: "Vestimenta", Refs: []VerseRef{
		{"1 Timoteo", 2, 9, "1TI", "1 Timothy 2:9"},
		{"Colosenses", 3, 12, "COL", "Colossians 3:12"},
		{"1 Pedro", 3, 3, "1PE", "1 Peter 3:3"},
	}},
}

// ListTopics devuelve los temas en el orden del catálogo.
func ListTopics() []TopicSummary {
	out := make([]TopicSummary, 0, len(catalog))
	for _, t := range catalog {
		out = append(out, TopicSummary{ID: t.ID, Name: t.Name})
	}
	return out
}

// LookupTopic busca un tema por su identificador exacto.
func LookupTopic(id string) (Topic, bool) {
	for _, t := range catalog {
		if t.ID == id {
			return t, true
		}
	}
	return Topic{}, false
}

// ResolveVersion aplica la regla de versión: ausente => rv1960;
// presente pero vacía o desconocida => inválida.
func ResolveVersion(raw string, provided bool) (string, bool) {
	if !provided {
		return VersionRV1960, true
	}
	if _, ok := providerBibleIDs[raw]; ok {
		return raw, true
	}
	return "", false
}

func (t Topic) summary() TopicSummary { return TopicSummary{ID: t.ID, Name: t.Name} }

func (t Topic) queryRefs() string {
	refs := make([]string, len(t.Refs))
	for i, r := range t.Refs {
		refs[i] = r.QueryRef
	}
	return strings.Join(refs, "; ")
}
