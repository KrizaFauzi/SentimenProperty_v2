// Package hf memeriksa model di Hugging Face sebelum diunduh: model ada dan publik, klasifikasi teks,
// punya daftar label (id2label), punya bobot + tokenizer, dan tidak melewati batas ukuran.
package hf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	ErrNotFound      = errors.New("hf: model tidak ditemukan atau privat")
	ErrGated         = errors.New("hf: model butuh persetujuan akses")
	ErrNotClassifier = errors.New("hf: bukan model klasifikasi teks")
	ErrNoLabels      = errors.New("hf: model tidak punya daftar label")
	ErrNoWeights     = errors.New("hf: model tidak punya file yang bisa dipakai")
	ErrTooLarge      = errors.New("hf: model terlalu besar")
	ErrUnavailable   = errors.New("hf: hugging face tidak bisa dihubungi")
)

// File adalah satu file di repo model.
type File struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Info adalah hasil pemeriksaan model yang lolos.
type Info struct {
	// Repo = ejaan kanonik dari Hugging Face; Revision = commit sha.
	Repo, Revision, PipelineTag, ModelType, License string
	// WeightsFormat: "safetensors" atau "bin" (worker mengonversi bin ke safetensors).
	WeightsFormat string
	Labels        map[string]string
	// Files = file yang akan diunduh; SizeBytes = jumlah ukurannya.
	Files     []File
	SizeBytes int64
}

// Client memanggil API publik Hugging Face.
type Client struct {
	BaseURL  string
	HTTP     *http.Client
	MaxBytes int64
}

// New membuat Client ke huggingface.co dengan timeout 10 detik.
func New(maxBytes int64) *Client {
	return &Client{BaseURL: "https://huggingface.co", HTTP: &http.Client{Timeout: 10 * time.Second}, MaxBytes: maxBytes}
}

type apiModel struct {
	ID          string          `json:"id"`
	SHA         string          `json:"sha"`
	PipelineTag string          `json:"pipeline_tag"`
	Gated       json.RawMessage `json:"gated"`
	Private     bool            `json:"private"`
	Config      struct {
		ModelType string `json:"model_type"`
	} `json:"config"`
	CardData *struct {
		License json.RawMessage `json:"license"`
	} `json:"cardData"`
	Siblings []struct {
		RFilename string `json:"rfilename"`
		Size      int64  `json:"size"`
	} `json:"siblings"`
}

func escapeRepo(repo string) string {
	owner, name, _ := strings.Cut(repo, "/")
	return url.PathEscape(owner) + "/" + url.PathEscape(name)
}

func unavailable(err error) error { return fmt.Errorf("%w: %v", ErrUnavailable, err) }

// get mengambil url dan mendekode JSON ke v. Status non-200 dikembalikan tanpa error.
func (c *Client) get(ctx context.Context, u string, v any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, unavailable(err)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return 0, unavailable(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, nil
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return 0, unavailable(err)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return 0, unavailable(err)
	}
	return http.StatusOK, nil
}

// Inspect memeriksa model `repo` pada `revision` ("" = main).
func (c *Client) Inspect(ctx context.Context, repo, revision string) (Info, error) {
	if revision == "" {
		revision = "main"
	}
	var m apiModel
	status, err := c.get(ctx, c.BaseURL+"/api/models/"+escapeRepo(repo)+"/revision/"+url.PathEscape(revision)+"?blobs=true", &m)
	switch {
	case err != nil:
		return Info{}, err
	case status == http.StatusNotFound || status == http.StatusUnauthorized:
		return Info{}, ErrNotFound
	case status != http.StatusOK:
		return Info{}, unavailable(fmt.Errorf("api models: status %d", status))
	}
	if m.ID == "" || m.SHA == "" {
		return Info{}, unavailable(errors.New("api models: id/sha kosong"))
	}
	if m.Private {
		return Info{}, ErrNotFound
	}
	if g := bytes.TrimSpace(m.Gated); len(g) > 0 && string(g) != "false" && string(g) != "null" {
		return Info{}, ErrGated
	}
	if m.PipelineTag != "text-classification" {
		return Info{}, ErrNotClassifier
	}

	siblings := make([]File, 0, len(m.Siblings))
	for _, s := range m.Siblings {
		siblings = append(siblings, File{Name: s.RFilename, Size: s.Size})
	}
	files, format, err := SelectFiles(siblings)
	if err != nil {
		return Info{}, err
	}
	var size int64
	for _, f := range files {
		size += f.Size
	}
	if size > c.MaxBytes {
		return Info{}, ErrTooLarge
	}

	var cfg struct {
		ID2Label map[string]string `json:"id2label"`
	}
	status, err = c.get(ctx, c.BaseURL+"/"+escapeRepo(m.ID)+"/resolve/"+url.PathEscape(m.SHA)+"/config.json", &cfg)
	if err != nil {
		return Info{}, err
	}
	if status != http.StatusOK {
		return Info{}, unavailable(fmt.Errorf("config.json: status %d", status))
	}
	if len(cfg.ID2Label) < 2 {
		return Info{}, ErrNoLabels
	}

	return Info{
		Repo: m.ID, Revision: m.SHA, PipelineTag: m.PipelineTag, ModelType: m.Config.ModelType,
		License: license(m), WeightsFormat: format, Labels: cfg.ID2Label, Files: files, SizeBytes: size,
	}, nil
}

// license: cardData.license bisa string atau daftar string.
func license(m apiModel) string {
	if m.CardData == nil {
		return ""
	}
	var s string
	if json.Unmarshal(m.CardData.License, &s) == nil {
		return s
	}
	var list []string
	if json.Unmarshal(m.CardData.License, &list) == nil && len(list) > 0 {
		return list[0]
	}
	return ""
}

var (
	tokenizerFiles = map[string]bool{
		"tokenizer.json": true, "tokenizer_config.json": true, "special_tokens_map.json": true,
		"added_tokens.json": true, "vocab.txt": true, "vocab.json": true, "merges.txt": true,
		"sentencepiece.bpe.model": true, "spiece.model": true,
	}
	safetensorsShard = regexp.MustCompile(`^model-\d+-of-\d+\.safetensors$`)
	binShard         = regexp.MustCompile(`^pytorch_model-\d+-of-\d+\.bin$`)
)

// weightSet memilih bobot satu format: file tunggal, atau shard + indeksnya.
func weightSet(names map[string]bool, single, index string, shard *regexp.Regexp) map[string]bool {
	if names[single] {
		return map[string]bool{single: true}
	}
	if !names[index] {
		return nil
	}
	set := map[string]bool{index: true}
	for n := range names {
		if shard.MatchString(n) {
			set[n] = true
		}
	}
	if len(set) == 1 {
		return nil
	}
	return set
}

// SelectFiles memilih file yang diunduh: config.json, bobot (safetensors diutamakan, lalu .bin), dan
// file tokenizer yang ada. Hanya file di akar repo. Urutan mengikuti daftar masukan.
func SelectFiles(siblings []File) ([]File, string, error) {
	names := map[string]bool{}
	for _, f := range siblings {
		names[f.Name] = true
	}
	if !names["config.json"] {
		return nil, "", ErrNoWeights
	}
	format := "safetensors"
	weights := weightSet(names, "model.safetensors", "model.safetensors.index.json", safetensorsShard)
	if weights == nil {
		format = "bin"
		weights = weightSet(names, "pytorch_model.bin", "pytorch_model.bin.index.json", binShard)
	}
	if weights == nil {
		return nil, "", ErrNoWeights
	}

	var files []File
	tokenizer := false
	for _, f := range siblings {
		switch {
		case f.Name == "config.json", weights[f.Name]:
			files = append(files, f)
		case tokenizerFiles[f.Name]:
			files = append(files, f)
			tokenizer = true
		}
	}
	if !tokenizer {
		return nil, "", ErrNoWeights
	}
	return files, format, nil
}
