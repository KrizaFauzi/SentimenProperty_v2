package hf

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

const okAPI = `{"id":"w11wo/x","sha":"abc","pipeline_tag":"text-classification","gated":false,
	"config":{"model_type":"roberta"},"cardData":{"license":"mit"},"siblings":[
	{"rfilename":"config.json","size":700},{"rfilename":"model.safetensors","size":1000},
	{"rfilename":"pytorch_model.bin","size":1000},{"rfilename":"tf_model.h5","size":1000},
	{"rfilename":"tokenizer.json","size":300},{"rfilename":"README.md","size":5}]}`

const okConfig = `{"id2label":{"0":"positive","1":"neutral","2":"negative"}}`

// fakeHub menyajikan API model dan config.json. Mencatat path yang diminta.
type fakeHub struct {
	apiStatus int
	api       string
	config    string
	delay     time.Duration
	paths     []string
}

func (f *fakeHub) server(t *testing.T) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.paths = append(f.paths, r.URL.Path+"?"+r.URL.RawQuery)
		if f.delay > 0 {
			time.Sleep(f.delay)
		}
		if strings.HasPrefix(r.URL.Path, "/api/models/") {
			if f.apiStatus != 0 {
				w.WriteHeader(f.apiStatus)
				return
			}
			_, _ = w.Write([]byte(f.api))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/config.json") {
			_, _ = w.Write([]byte(f.config))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	c := New(1 << 30)
	c.BaseURL = srv.URL
	return c
}

func TestInspect_OK(t *testing.T) {
	hub := &fakeHub{api: okAPI, config: okConfig}
	info, err := hub.server(t).Inspect(context.Background(), "w11wo/x", "")
	if err != nil {
		t.Fatal(err)
	}
	want := Info{
		Repo: "w11wo/x", Revision: "abc", PipelineTag: "text-classification", ModelType: "roberta",
		License: "mit", WeightsFormat: "safetensors",
		Labels:    map[string]string{"0": "positive", "1": "neutral", "2": "negative"},
		Files:     []File{{"config.json", 700}, {"model.safetensors", 1000}, {"tokenizer.json", 300}},
		SizeBytes: 2000,
	}
	if !reflect.DeepEqual(info, want) {
		t.Fatalf("info = %+v\nwant %+v", info, want)
	}
	if hub.paths[0] != "/api/models/w11wo/x/revision/main?blobs=true" {
		t.Fatalf("api path = %q", hub.paths[0])
	}
	if hub.paths[1] != "/w11wo/x/resolve/abc/config.json?" {
		t.Fatalf("config path = %q (harus memakai sha, bukan main)", hub.paths[1])
	}
}

func TestInspect_Revision(t *testing.T) {
	hub := &fakeHub{api: okAPI, config: okConfig}
	if _, err := hub.server(t).Inspect(context.Background(), "w11wo/x", "abc"); err != nil {
		t.Fatal(err)
	}
	if hub.paths[0] != "/api/models/w11wo/x/revision/abc?blobs=true" {
		t.Fatalf("api path = %q", hub.paths[0])
	}
}

func TestInspect_CanonicalRepo(t *testing.T) {
	hub := &fakeHub{api: okAPI, config: okConfig}
	info, err := hub.server(t).Inspect(context.Background(), "W11WO/X", "")
	if err != nil {
		t.Fatal(err)
	}
	if info.Repo != "w11wo/x" {
		t.Fatalf("repo = %q", info.Repo)
	}
	if hub.paths[1] != "/w11wo/x/resolve/abc/config.json?" {
		t.Fatalf("config path = %q", hub.paths[1])
	}
}

func TestInspect_LicenseShapes(t *testing.T) {
	list := strings.Replace(okAPI, `"license":"mit"`, `"license":["apache-2.0","mit"]`, 1)
	info, err := (&fakeHub{api: list, config: okConfig}).server(t).Inspect(context.Background(), "w11wo/x", "")
	if err != nil || info.License != "apache-2.0" {
		t.Fatalf("list license = %q, %v", info.License, err)
	}
	none := strings.Replace(okAPI, `"cardData":{"license":"mit"},`, ``, 1)
	info, err = (&fakeHub{api: none, config: okConfig}).server(t).Inspect(context.Background(), "w11wo/x", "")
	if err != nil || info.License != "" {
		t.Fatalf("no cardData license = %q, %v", info.License, err)
	}
}

func TestInspect_Errors(t *testing.T) {
	onlyTF := `{"id":"a/b","sha":"abc","pipeline_tag":"text-classification","gated":false,"siblings":[
		{"rfilename":"config.json","size":1},{"rfilename":"tf_model.h5","size":1},{"rfilename":"vocab.txt","size":1}]}`
	cases := []struct {
		name string
		hub  fakeHub
		max  int64
		want error
	}{
		{"404", fakeHub{apiStatus: 404}, 0, ErrNotFound},
		{"401", fakeHub{apiStatus: 401}, 0, ErrNotFound},
		{"private", fakeHub{api: strings.Replace(okAPI, `"gated":false`, `"gated":false,"private":true`, 1), config: okConfig}, 0, ErrNotFound},
		{"gated", fakeHub{api: strings.Replace(okAPI, `"gated":false`, `"gated":"manual"`, 1), config: okConfig}, 0, ErrGated},
		{"fill-mask", fakeHub{api: strings.Replace(okAPI, "text-classification", "fill-mask", 1), config: okConfig}, 0, ErrNotClassifier},
		{"no id2label", fakeHub{api: okAPI, config: `{"model_type":"bert"}`}, 0, ErrNoLabels},
		{"one label", fakeHub{api: okAPI, config: `{"id2label":{"0":"x"}}`}, 0, ErrNoLabels},
		{"only tf", fakeHub{api: onlyTF, config: okConfig}, 0, ErrNoWeights},
		{"too large", fakeHub{api: okAPI, config: okConfig}, 1999, ErrTooLarge},
		{"500", fakeHub{apiStatus: 500}, 0, ErrUnavailable},
		{"bad json", fakeHub{api: `{`}, 0, ErrUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.hub.server(t)
			if tc.max > 0 {
				c.MaxBytes = tc.max
			}
			_, err := c.Inspect(context.Background(), "w11wo/x", "")
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestInspect_Timeout(t *testing.T) {
	hub := &fakeHub{api: okAPI, config: okConfig, delay: 200 * time.Millisecond}
	c := hub.server(t)
	c.HTTP.Timeout = 50 * time.Millisecond
	if _, err := c.Inspect(context.Background(), "w11wo/x", ""); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
}

func TestSelectFiles(t *testing.T) {
	sharded := []File{
		{"config.json", 1}, {"model-00001-of-00002.safetensors", 10}, {"model-00002-of-00002.safetensors", 10},
		{"model.safetensors.index.json", 2}, {"vocab.txt", 3}, {"flax_model.msgpack", 99},
	}
	files, format, err := SelectFiles(sharded)
	if err != nil || format != "safetensors" {
		t.Fatalf("sharded: %v %q", err, format)
	}
	want := []File{{"config.json", 1}, {"model-00001-of-00002.safetensors", 10}, {"model-00002-of-00002.safetensors", 10},
		{"model.safetensors.index.json", 2}, {"vocab.txt", 3}}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("sharded files = %+v", files)
	}

	files, format, err = SelectFiles([]File{{"config.json", 1}, {"pytorch_model.bin", 10}, {"vocab.txt", 3}})
	if err != nil || format != "bin" || len(files) != 3 {
		t.Fatalf("bin: %v %q %+v", err, format, files)
	}

	shardedBin := []File{{"config.json", 1}, {"pytorch_model-00001-of-00002.bin", 5},
		{"pytorch_model-00002-of-00002.bin", 5}, {"pytorch_model.bin.index.json", 1}, {"spiece.model", 1}}
	files, format, err = SelectFiles(shardedBin)
	if err != nil || format != "bin" || len(files) != 5 {
		t.Fatalf("sharded bin: %v %q %+v", err, format, files)
	}

	if _, _, err := SelectFiles([]File{{"config.json", 1}, {"model.safetensors", 1}}); !errors.Is(err, ErrNoWeights) {
		t.Fatalf("tanpa tokenizer: %v", err)
	}
	if _, _, err := SelectFiles([]File{{"model.safetensors", 1}, {"vocab.txt", 1}}); !errors.Is(err, ErrNoWeights) {
		t.Fatalf("tanpa config: %v", err)
	}
	// Subfolder (mis. onnx/model.safetensors) bukan bobot utama.
	if _, _, err := SelectFiles([]File{{"config.json", 1}, {"onnx/model.safetensors", 1}, {"vocab.txt", 1}}); !errors.Is(err, ErrNoWeights) {
		t.Fatalf("subfolder: %v", err)
	}
}
