package vibe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var (
	// ErrTEIBadStatus marks non-200 TEI responses (status is in the wrap message).
	ErrTEIBadStatus = errors.New("vibe: tei bad status")
	// ErrTEIMismatch marks a vector-count mismatch for the batch.
	ErrTEIMismatch = errors.New("vibe: tei vector count mismatch")
)

// Embedder turns texts into dense vectors. Implementations must return
// one vector per input text, in order.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// TEIEmbedder talks to a Text Embeddings Inference server (CPU image is
// enough for dev/eval scale). No third-party client: the /embed endpoint
// takes {"inputs": [...]} and returns [[f32]].
type TEIEmbedder struct {
	BaseURL string
	Client  *http.Client
}

// NewTEI builds an embedder for a TEI base URL such as http://localhost:18081.
// Client stays nil for http.DefaultClient; every call carries its own
// timeout via context.
func NewTEI(baseURL string) *TEIEmbedder {
	return &TEIEmbedder{BaseURL: baseURL, Client: nil}
}

// teiTimeout bounds one embedding call.
const teiTimeout = 120 * time.Second

// Embed posts a batch and decodes the dense vectors.
func (e *TEIEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, teiTimeout)
	defer cancel()
	body, err := json.Marshal(map[string]any{"inputs": texts})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		e.BaseURL+"/embed",
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := e.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("vibe: tei embed status %d: %w", resp.StatusCode, ErrTEIBadStatus)
	}
	var vecs [][]float32
	dec := json.NewDecoder(bytes.NewReader(raw))
	err = dec.Decode(&vecs)
	if err != nil {
		return nil, fmt.Errorf("vibe: tei decode: %w", err)
	}
	if len(vecs) != len(texts) {
		return nil, fmt.Errorf(
			"vibe: tei got %d vectors for %d texts: %w",
			len(vecs),
			len(texts),
			ErrTEIMismatch,
		)
	}

	return vecs, nil
}
