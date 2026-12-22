package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/summary"
)

type fakeSummaryStore struct {
	fps      []string
	fpCalls  int
	fpErr    error
	loadErr  error
	raw      summary.Raw
	loads    int
	from, to time.Time
	owners   []string // owner tiap panggilan Fingerprint/Load, berurutan
}

func (f *fakeSummaryStore) Fingerprint(_ context.Context, owner string) (string, error) {
	f.owners = append(f.owners, owner)
	if f.fpErr != nil {
		return "", f.fpErr
	}
	i := f.fpCalls
	if i >= len(f.fps) {
		i = len(f.fps) - 1
	}
	f.fpCalls++
	return f.fps[i], nil
}

func (f *fakeSummaryStore) Load(_ context.Context, owner string, from, to time.Time) (summary.Raw, error) {
	f.owners = append(f.owners, owner)
	f.loads++
	f.from, f.to = from, to
	return f.raw, f.loadErr
}

type fakeSummaryCache struct {
	data    map[string][]byte
	getErr  error
	setErr  error
	sets    []string
	ttls    []time.Duration
	getKeys []string
}

func (c *fakeSummaryCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	c.getKeys = append(c.getKeys, key)
	if c.getErr != nil {
		return nil, false, c.getErr
	}
	v, ok := c.data[key]
	return v, ok, nil
}

func (c *fakeSummaryCache) Set(_ context.Context, key string, val []byte, ttl time.Duration) error {
	if c.setErr != nil {
		return c.setErr
	}
	c.sets = append(c.sets, key)
	c.ttls = append(c.ttls, ttl)
	c.data[key] = val
	return nil
}

var summaryNow = time.Date(2026, 12, 20, 9, 0, 0, 0, summary.WIB)

func summaryRouter(st SummaryStore, c SummaryCache, withCookie bool) (http.Handler, []*http.Cookie) {
	s := newFakeSessions()
	cookies := validSession(s, summaryNow.Add(time.Hour))
	if !withCookie {
		cookies = nil
	}
	d := Deps{Sessions: s, Now: func() time.Time { return summaryNow }, Summary: st}
	if c != nil {
		d.SummaryCache = c
	}
	return NewRouter(d), cookies
}

func getSummary(h http.Handler, cookies []*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/summary", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSummaryRequiresLogin(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	h, _ := summaryRouter(st, nil, false)
	rec := getSummary(h, nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"unauthenticated"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if st.loads != 0 {
		t.Fatal("Load tidak boleh dipanggil")
	}
}

func TestSummaryMissComputesAndCaches(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	c := &fakeSummaryCache{data: map[string][]byte{}}
	h, ck := summaryRouter(st, c, true)
	rec := getSummary(h, ck)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if st.loads != 1 {
		t.Fatalf("loads = %d", st.loads)
	}
	if st.from.Format(time.DateOnly) != "2026-11-21" || st.to.Format(time.DateOnly) != "2026-12-20" {
		t.Fatalf("period %v - %v", st.from, st.to)
	}
	key := summary.CacheKey("u1", "A", summaryNow, summary.Period30)
	if len(c.sets) != 1 || c.sets[0] != key || c.ttls[0] != 24*time.Hour {
		t.Fatalf("sets %v ttls %v", c.sets, c.ttls)
	}
	if string(c.data[key]) != rec.Body.String() {
		t.Fatal("body cache != respons")
	}
}

func TestSummaryHitSkipsLoad(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	c := &fakeSummaryCache{data: map[string][]byte{summary.CacheKey("u1", "A", summaryNow, summary.Period30): []byte(`{"x":1}`)}}
	h, ck := summaryRouter(st, c, true)
	rec := getSummary(h, ck)
	if rec.Code != 200 || rec.Body.String() != `{"x":1}` || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %q %q", rec.Code, rec.Body, rec.Header().Get("Content-Type"))
	}
	if st.loads != 0 {
		t.Fatal("Load tidak boleh dipanggil")
	}
}

func TestSummaryCacheErrorStillServes(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	c := &fakeSummaryCache{data: map[string][]byte{}, getErr: errors.New("redis mati"), setErr: errors.New("redis mati")}
	h, ck := summaryRouter(st, c, true)
	rec := getSummary(h, ck)
	if rec.Code != 200 || st.loads != 1 || !strings.Contains(rec.Body.String(), `"texts":[]`) {
		t.Fatalf("got %d loads=%d %s", rec.Code, st.loads, rec.Body)
	}
}

func TestSummaryKeyFollowsFingerprint(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A", "A,B"}}
	c := &fakeSummaryCache{data: map[string][]byte{}}
	h, ck := summaryRouter(st, c, true)
	getSummary(h, ck)
	getSummary(h, ck)
	if len(c.sets) != 2 || c.sets[0] == c.sets[1] || st.loads != 2 {
		t.Fatalf("sets %v loads %d", c.sets, st.loads)
	}
}

func TestSummaryStoreError(t *testing.T) {
	for name, st := range map[string]*fakeSummaryStore{
		"fingerprint": {fpErr: errors.New("db")},
		"load":        {fps: []string{"A"}, loadErr: errors.New("db")},
	} {
		h, ck := summaryRouter(st, nil, true)
		rec := getSummary(h, ck)
		if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"code":"db_unavailable"`) {
			t.Fatalf("%s: got %d %s", name, rec.Code, rec.Body)
		}
	}
}

func TestSummaryEmptyIsOK(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{""}}
	h, ck := summaryRouter(st, nil, true)
	rec := getSummary(h, ck)
	if rec.Code != 200 {
		t.Fatalf("got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"texts":[]`) || !strings.Contains(body, `"unmatched":{"pos":0`) {
		t.Fatalf("body %s", body)
	}
}

func getSummaryQuery(h http.Handler, cookies []*http.Cookie, q string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/summary"+q, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSummaryAspectParam(t *testing.T) {
	id := "3578"
	st := &fakeSummaryStore{fps: []string{"A"}, raw: summary.Raw{
		Regions: []summary.RegionRow{{ID: id, Nama: "Kota Surabaya"}},
		Texts: []summary.TextRow{
			{Teks: "a", DaerahID: &id, Tanggal: summaryNow, Kind: "neg", Aspects: []string{"Banjir"}},
			{Teks: "b", DaerahID: &id, Tanggal: summaryNow, Kind: "pos"},
		},
	}}
	c := &fakeSummaryCache{data: map[string][]byte{}}
	h, ck := summaryRouter(st, c, true)

	rec := getSummaryQuery(h, ck, "?aspek=Banjir")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"counts":{"pos":0,"neu":0,"neg":1}`) {
		t.Fatalf("banjir: %d %s", rec.Code, rec.Body)
	}
	// Peringkat memakai saringan dan cache yang sama.
	rec = getSummaryQuery(h, ck, "/regions?aspek=Banjir")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"total":1,"score":-1`) || st.loads != 1 {
		t.Fatalf("peringkat: %d %s (loads %d)", rec.Code, rec.Body, st.loads)
	}
	getSummaryQuery(h, ck, "")
	if st.loads != 2 || len(c.sets) != 2 || c.sets[0] == c.sets[1] {
		t.Fatalf("tanpa aspek harus key sendiri: %v", c.sets)
	}
	for _, q := range []string{"?aspek=x", "/regions?aspek=x"} {
		rec = getSummaryQuery(h, ck, q)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"invalid_aspect"`) {
			t.Fatalf("%s: %d %s", q, rec.Code, rec.Body)
		}
	}
}

func TestSummaryPeriodParam(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	c := &fakeSummaryCache{data: map[string][]byte{}}
	h, ck := summaryRouter(st, c, true)

	rec := getSummaryQuery(h, ck, "?periode=90")
	if rec.Code != 200 || st.from.Format(time.DateOnly) != "2026-09-22" || st.to.Format(time.DateOnly) != "2026-12-20" {
		t.Fatalf("90: %d %v %v", rec.Code, st.from, st.to)
	}
	if !strings.Contains(rec.Body.String(), `"period":"90"`) {
		t.Fatalf("body %s", rec.Body)
	}

	getSummaryQuery(h, ck, "")
	if st.from.Format(time.DateOnly) != "2026-11-21" {
		t.Fatalf("tanpa parameter harus 30 hari: %v", st.from)
	}
	if len(c.sets) != 2 || c.sets[0] == c.sets[1] ||
		c.sets[0] != summary.CacheKey("u1", "A", summaryNow, summary.Period90) ||
		c.sets[1] != summary.CacheKey("u1", "A", summaryNow, summary.Period30) {
		t.Fatalf("sets %v", c.sets)
	}

	getSummaryQuery(h, ck, "?periode=semua")
	if !st.from.IsZero() {
		t.Fatalf("semua: from harus nol, got %v", st.from)
	}

	loads := st.loads
	rec = getSummaryQuery(h, ck, "?periode=x")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"invalid_period"`) || st.loads != loads {
		t.Fatalf("x: %d %s", rec.Code, rec.Body)
	}
}

// rawRegions: n daerah r01..rNN, masing-masing satu teks negatif hari ini → semua "Data kurang", jadi
// peringkat mengikuti urutan masukan (rank i = r0i).
func rawRegions(n int) summary.Raw {
	var raw summary.Raw
	for i := 1; i <= n; i++ {
		id := fmt.Sprintf("r%02d", i)
		raw.Regions = append(raw.Regions, summary.RegionRow{ID: id, Nama: "Daerah " + id})
		raw.Texts = append(raw.Texts, summary.TextRow{Teks: "x", DaerahID: &id, Tanggal: summaryNow, Kind: "neg"})
	}
	return raw
}

func getRegions(h http.Handler, cookies []*http.Cookie, q string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/summary/regions"+q, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeRegionPage(t *testing.T, rec *httptest.ResponseRecorder) summary.RegionPage {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	var p summary.RegionPage
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSummaryRegionsRequiresLogin(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	h, _ := summaryRouter(st, nil, false)
	if rec := getRegions(h, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestSummaryRegionsInvalidPeriod(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	h, ck := summaryRouter(st, nil, true)
	rec := getRegions(h, ck, "?periode=7")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"invalid_period"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestSummaryRegionsInvalidPage(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	h, ck := summaryRouter(st, nil, true)
	for _, p := range []string{"0", "-1", "abc"} {
		rec := getRegions(h, ck, "?page="+p)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"invalid_page"`) {
			t.Fatalf("page=%s: got %d %s", p, rec.Code, rec.Body)
		}
	}
	if st.loads != 0 {
		t.Fatal("Load tidak boleh dipanggil")
	}
}

func TestSummaryRegionsPage(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}, raw: rawRegions(12)}
	h, ck := summaryRouter(st, nil, true)
	p := decodeRegionPage(t, getRegions(h, ck, "?page=2"))
	if p.Period != "30" || p.Page != 2 || p.PageSize != 10 || p.Total != 12 || p.TotalPages != 2 {
		t.Fatalf("%+v", p)
	}
	if len(p.Items) != 2 || p.Items[0].Rank != 11 || p.Items[0].ID != "r11" || p.Items[0].Kind != "nodata" {
		t.Fatalf("items %+v", p.Items)
	}
	if p := decodeRegionPage(t, getRegions(h, ck, "?periode=90")); p.Page != 1 || p.Period != "90" || len(p.Items) != 10 {
		t.Fatalf("tanpa page: %+v", p)
	}
}

func TestSummaryRegionsFocus(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}, raw: rawRegions(12)}
	h, ck := summaryRouter(st, nil, true)
	if p := decodeRegionPage(t, getRegions(h, ck, "?page=1&daerah=r11")); p.Page != 2 {
		t.Fatalf("page = %d", p.Page)
	}
}

func TestSummaryRegionsSharesSummaryCache(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}, raw: rawRegions(12)}
	c := &fakeSummaryCache{data: map[string][]byte{}}
	h, ck := summaryRouter(st, c, true)
	getSummaryQuery(h, ck, "?periode=90")
	p := decodeRegionPage(t, getRegions(h, ck, "?periode=90"))
	if st.loads != 1 || len(c.getKeys) != 2 || c.getKeys[0] != c.getKeys[1] || p.Total != 12 {
		t.Fatalf("loads=%d getKeys=%v total=%d", st.loads, c.getKeys, p.Total)
	}
}

func TestSummaryRegionsDBError(t *testing.T) {
	st := &fakeSummaryStore{fpErr: errors.New("db")}
	h, ck := summaryRouter(st, nil, true)
	rec := getRegions(h, ck, "")
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"code":"db_unavailable"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

// Ringkasan dibaca dan di-cache per akun: owner diteruskan ke store, dan key cache u2 berbeda dari u1.
func TestSummaryPerUser(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	c := &fakeSummaryCache{data: map[string][]byte{}}
	h, ck := summaryRouter(st, c, true)
	if rec := getSummary(h, ck); rec.Code != 200 {
		t.Fatalf("u1 = %d %s", rec.Code, rec.Body.String())
	}
	if want := []string{"u1", "u1"}; !reflect.DeepEqual(st.owners, want) {
		t.Fatalf("owners = %v, want %v", st.owners, want)
	}
	if len(c.sets) != 1 || c.sets[0] != summary.CacheKey("u1", "A", summaryNow, summary.Period30) {
		t.Fatalf("sets = %v", c.sets)
	}
	// u1 sudah mengisi cache; u2 dengan sidik jari sama tidak boleh memakainya.
	st.owners = nil
	s := newFakeSessions()
	s.sessions[auth.HashToken("tok-b")] = fakeSession{user: userB, expires: summaryNow.Add(time.Hour)}
	d := Deps{Sessions: s, Now: func() time.Time { return summaryNow }, Summary: st, SummaryCache: c}
	rec := getSummary(NewRouter(d), []*http.Cookie{{Name: sessionCookieName, Value: "tok-b"}})
	if rec.Code != 200 || st.loads != 2 {
		t.Fatalf("u2 = %d, loads = %d", rec.Code, st.loads)
	}
	if want := []string{"u2", "u2"}; !reflect.DeepEqual(st.owners, want) {
		t.Fatalf("owners u2 = %v, want %v", st.owners, want)
	}
	if len(c.sets) != 2 || c.sets[1] != summary.CacheKey("u2", "A", summaryNow, summary.Period30) {
		t.Fatalf("sets = %v", c.sets)
	}
}
