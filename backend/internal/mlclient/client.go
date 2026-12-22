// Package mlclient adalah klien HTTP ke layanan ml-api (FastAPI).
package mlclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/training"
)

// ErrInvalid menandakan ml-api menolak input (HTTP 422): library atau langkah tidak valid, atau teks terlalu banyak.
var ErrInvalid = errors.New("ml-api: input tidak valid")

// Token adalah hasil preprocessing satu token/teks dari ml-api.
type Token struct {
	Original string  `json:"original"`
	Result   *string `json:"result"`
}

// Client memanggil endpoint ml-api.
type Client struct {
	baseURL string
	hc      *http.Client
}

// New membuat Client untuk baseURL, mis. http://ml-api:8000.
func New(baseURL string, hc *http.Client) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), hc: hc}
}

// Health memanggil GET /health; status selain 200 adalah error.
func (c *Client) Health(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ml-api health: status %d", resp.StatusCode)
	}
	return nil
}

type preprocessRequest struct {
	Library    string              `json:"library"`
	Preprocess training.Preprocess `json:"preprocess"`
	Texts      []string            `json:"texts"`
}

type preprocessResponse struct {
	Items [][]Token `json:"items"`
}

// Preprocess memanggil POST /preprocess dan mengembalikan hasil per teks.
// Status 422 dikembalikan sebagai ErrInvalid; status lain selain 200 adalah error biasa.
func (c *Client) Preprocess(ctx context.Context, library string, steps training.Preprocess, texts []string) ([][]Token, error) {
	payload, err := json.Marshal(preprocessRequest{Library: library, Preprocess: steps, Texts: texts})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/preprocess", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnprocessableEntity:
		return nil, ErrInvalid
	default:
		return nil, fmt.Errorf("ml-api preprocess: status %d", resp.StatusCode)
	}
	var out preprocessResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("ml-api preprocess: decode: %w", err)
	}
	return out.Items, nil
}
