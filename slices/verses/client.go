package verses

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Errores centinela que el handler traduce a 502 y 504.
var (
	ErrProviderFailed  = errors.New("verses: fallo del proveedor")
	ErrProviderTimeout = errors.New("verses: timeout del proveedor")
)

// DefaultBaseURL es el host de bibleverse-api.com.
const DefaultBaseURL = "https://api.bibleverse-api.com"

// Provider obtiene el texto de los versículos de un tema.
type Provider interface {
	Fetch(ctx context.Context, topic Topic, version string) ([]Verse, string, error)
}

// BibleVerseClient implementa Provider contra bibleverse-api.com.
type BibleVerseClient struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
}

// NewBibleVerseClient crea el cliente con timeout global por petición.
func NewBibleVerseClient(baseURL, apiKey string, timeout time.Duration) *BibleVerseClient {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &BibleVerseClient{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		APIKey:     apiKey,
		HTTPClient: &http.Client{Timeout: timeout},
	}
}

type passagesResponse struct {
	Attribution string `json:"attribution"`
	Passages    []struct {
		Book     string `json:"book"`
		Chapters []struct {
			Chapter int `json:"chapter"`
			Verses  []struct {
				Verse int    `json:"verse"`
				Text  string `json:"text"`
			} `json:"verses"`
		} `json:"chapters"`
	} `json:"passages"`
}

type verseKey struct {
	book    string
	chapter int
	verse   int
}

// Fetch consulta todas las referencias del tema en una sola petición.
func (c *BibleVerseClient) Fetch(ctx context.Context, topic Topic, version string) ([]Verse, string, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, "", fmt.Errorf("%w: BIBLEVERSE_API_KEY no configurada", ErrProviderFailed)
	}
	bibleID, ok := providerBibleIDs[version]
	if !ok {
		return nil, "", fmt.Errorf("%w: version no soportada", ErrProviderFailed)
	}

	endpoint := fmt.Sprintf("%s/v1/bibles/%s/passages?ref=%s",
		c.BaseURL, url.PathEscape(bibleID), url.QueryEscape(topic.queryRefs()))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %v", ErrProviderFailed, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, "", classify(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("%w: el proveedor respondio HTTP %d", ErrProviderFailed, resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", classify(err)
	}
	var pr passagesResponse
	if err := json.Unmarshal(body, &pr); err != nil {
		return nil, "", fmt.Errorf("%w: JSON invalido", ErrProviderFailed)
	}

	found := map[verseKey]string{}
	for _, p := range pr.Passages {
		for _, ch := range p.Chapters {
			for _, v := range ch.Verses {
				found[verseKey{strings.ToUpper(p.Book), ch.Chapter, v.Verse}] = v.Text
			}
		}
	}

	out := make([]Verse, 0, len(topic.Refs))
	for _, ref := range topic.Refs {
		text := strings.TrimSpace(found[verseKey{strings.ToUpper(ref.BookCode), ref.Chapter, ref.Verse}])
		if text == "" {
			return nil, "", fmt.Errorf("%w: falta %s en la respuesta", ErrProviderFailed, ref.QueryRef)
		}
		out = append(out, Verse{Book: ref.Book, Chapter: ref.Chapter, Verse: ref.Verse, Text: text, Version: version})
	}
	return out, pr.Attribution, nil
}

func classify(err error) error {
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return ErrProviderTimeout
	}
	// No se incluye err: la URL del error podria contener datos sensibles.
	return fmt.Errorf("%w: error de red", ErrProviderFailed)
}
