package mlclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/training"
)

func TestHealth(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		wantErr bool
	}{
		{"ok", http.StatusOK, false},
		{"server error", http.StatusInternalServerError, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/health" {
					t.Errorf("path = %q, want /health", r.URL.Path)
				}
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			err := New(srv.URL, srv.Client()).Health(context.Background())
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestHealth_Unreachable(t *testing.T) {
	if err := New("http://127.0.0.1:1", http.DefaultClient).Health(context.Background()); err == nil {
		t.Fatal("want error for unreachable server")
	}
}

func TestPreprocess_OK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/preprocess" {
			t.Errorf("path = %q, want /preprocess", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("content-type = %q, want application/json", ct)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["library"] != "sastrawi" {
			t.Errorf("library = %v, want sastrawi", body["library"])
		}
		pre, ok := body["preprocess"].(map[string]any)
		if !ok {
			t.Fatalf("preprocess = %#v, want object", body["preprocess"])
		}
		for _, k := range []string{"caseFolding", "cleanSymbols", "stopwords", "lemmatize"} {
			if _, ok := pre[k]; !ok {
				t.Errorf("preprocess missing key %q", k)
			}
		}
		if pre["stopwords"] != true || pre["lemmatize"] != false {
			t.Errorf("preprocess = %#v, want stopwords=true lemmatize=false", pre)
		}
		texts, ok := body["texts"].([]any)
		if !ok || len(texts) != 2 || texts[0] != "Halo dunia" {
			t.Errorf("texts = %#v, want [Halo dunia, ...]", body["texts"])
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"items":[[{"original":"Halo dunia","result":"halo dunia"}],[{"original":"!!!","result":null}]]}`)
	}))
	defer srv.Close()

	steps := training.Preprocess{CaseFolding: true, CleanSymbols: true, Stopwords: true, Lemmatize: false}
	items, err := New(srv.URL, srv.Client()).Preprocess(context.Background(), "sastrawi", steps, []string{"Halo dunia", "!!!"})
	if err != nil {
		t.Fatalf("Preprocess: %v", err)
	}
	if len(items) != 2 || len(items[0]) != 1 {
		t.Fatalf("items shape = %#v", items)
	}
	if items[0][0].Original != "Halo dunia" || items[0][0].Result == nil || *items[0][0].Result != "halo dunia" {
		t.Errorf("items[0][0] = %#v", items[0][0])
	}
	if items[1][0].Result != nil {
		t.Errorf("items[1][0].Result = %v, want nil", *items[1][0].Result)
	}
}

func TestPreprocess_422(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
	}))
	defer srv.Close()

	_, err := New(srv.URL, srv.Client()).Preprocess(context.Background(), "sastrawi", training.Preprocess{}, []string{"a"})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
}

func TestPreprocess_500(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	_, err := New(srv.URL, srv.Client()).Preprocess(context.Background(), "sastrawi", training.Preprocess{}, []string{"a"})
	if err == nil {
		t.Fatal("want error for 500")
	}
	if errors.Is(err, ErrInvalid) {
		t.Fatalf("500 must not be ErrInvalid, got %v", err)
	}
}
