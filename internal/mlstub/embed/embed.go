// Package embed — клиент Text Embeddings Inference с моделью multilingual-e5.
//
// e5 требует префиксов: "query: " для запросов и симметричного сравнения, "passage: " для документов поиска.
package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/pgvector/pgvector-go"
)

// Dim — размерность multilingual-e5-base, совпадает с vector(768) в схеме.
const Dim = 768

const batchSize = 32

type Client struct {
	url  string
	http *http.Client
}

func New(url string) *Client {
	return &Client{url: url, http: &http.Client{Timeout: 2 * time.Minute}}
}

// Query — эмбеддинги для запросов и для сравнения текстов между собой (новость ↔ профиль).
func (c *Client) Query(ctx context.Context, texts ...string) ([]pgvector.Vector, error) {
	return c.embed(ctx, "query: ", texts)
}

// Passage — эмбеддинги фрагментов, среди которых ищем (чанки аналитики).
func (c *Client) Passage(ctx context.Context, texts ...string) ([]pgvector.Vector, error) {
	return c.embed(ctx, "passage: ", texts)
}

func (c *Client) embed(ctx context.Context, prefix string, texts []string) ([]pgvector.Vector, error) {
	out := make([]pgvector.Vector, 0, len(texts))
	for start := 0; start < len(texts); start += batchSize {
		batch := texts[start:min(start+batchSize, len(texts))]
		inputs := make([]string, len(batch))
		for i, t := range batch {
			inputs[i] = prefix + t
		}
		vecs, err := c.call(ctx, inputs)
		if err != nil {
			return nil, err
		}
		for _, v := range vecs {
			out = append(out, pgvector.NewVector(v))
		}
	}
	return out, nil
}

func (c *Client) call(ctx context.Context, inputs []string) ([][]float32, error) {
	body, err := json.Marshal(map[string]any{"inputs": inputs, "normalize": true, "truncate": true})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url+"/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("embeddings: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("embeddings: status %d: %s", resp.StatusCode, msg)
	}
	var vecs [][]float32
	if err := json.NewDecoder(resp.Body).Decode(&vecs); err != nil {
		return nil, fmt.Errorf("embeddings: decode: %w", err)
	}
	if len(vecs) != len(inputs) {
		return nil, fmt.Errorf("embeddings: got %d vectors for %d inputs", len(vecs), len(inputs))
	}
	return vecs, nil
}

// Cosine — косинусная близость нормализованных векторов (скалярное произведение).
func Cosine(a, b pgvector.Vector) float64 {
	x, y := a.Slice(), b.Slice()
	if len(x) != len(y) {
		return 0
	}
	var s float64
	for i := range x {
		s += float64(x[i]) * float64(y[i])
	}
	return s
}
