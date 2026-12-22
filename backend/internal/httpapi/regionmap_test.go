package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/KrizaFauzi/sentimen-property/backend/internal/auth"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/regionmap"
	"github.com/KrizaFauzi/sentimen-property/backend/internal/summary"
)

func getMap(h http.Handler, cookies []*http.Cookie, q string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/map"+q, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRegionMapRequiresLogin(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	h, _ := summaryRouter(st, nil, false)
	if rec := getMap(h, nil, ""); rec.Code != http.StatusUnauthorized || st.loads != 0 {
		t.Fatalf("got %d loads=%d", rec.Code, st.loads)
	}
}

func TestRegionMapInvalidPeriod(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	h, ck := summaryRouter(st, nil, true)
	rec := getMap(h, ck, "?periode=7")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"invalid_period"`) || st.loads != 0 {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

func TestRegionMapComputesThenCaches(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}, raw: rawRegions(2)}
	c := &fakeSummaryCache{data: map[string][]byte{}}
	h, ck := summaryRouter(st, c, true)
	rec := getMap(h, ck, "?periode=90")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	var m regionmap.Map
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m.Period != "90" || len(m.Regions) != 2 || m.Regions[0].Counts.Neg != 1 || len(m.AreaTexts) != 2 {
		t.Fatalf("%+v", m)
	}
	if st.from.Format(time.DateOnly) != "2026-09-22" || st.to.Format(time.DateOnly) != "2026-12-20" {
		t.Fatalf("periode %v - %v", st.from, st.to)
	}
	key := regionmap.CacheKey("u1", "A", summaryNow, summary.Period90)
	if len(c.sets) != 1 || c.sets[0] != key || c.ttls[0] != 24*time.Hour {
		t.Fatalf("sets %v ttls %v", c.sets, c.ttls)
	}
	again := getMap(h, ck, "?periode=90")
	if st.loads != 1 || again.Body.String() != rec.Body.String() {
		t.Fatalf("request kedua harus dari cache: loads=%d", st.loads)
	}
}

func TestRegionMapCacheErrorStillServes(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}}
	c := &fakeSummaryCache{data: map[string][]byte{}, getErr: errors.New("redis mati"), setErr: errors.New("redis mati")}
	h, ck := summaryRouter(st, c, true)
	if rec := getMap(h, ck, ""); rec.Code != 200 || st.loads != 1 {
		t.Fatalf("got %d loads=%d", rec.Code, st.loads)
	}
}

func TestRegionMapStoreError(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}, loadErr: errors.New("db")}
	h, ck := summaryRouter(st, nil, true)
	rec := getMap(h, ck, "")
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"code":"db_unavailable"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

// Akun kedua tanpa hasil aktif tidak melihat data akun pertama, walau cache akun pertama sudah terisi.
func TestRegionMapPerUser(t *testing.T) {
	st := &fakeSummaryStore{fps: []string{"A"}, raw: rawRegions(2)}
	c := &fakeSummaryCache{data: map[string][]byte{}}
	h, ck := summaryRouter(st, c, true)
	if rec := getMap(h, ck, ""); rec.Code != 200 {
		t.Fatalf("u1 = %d", rec.Code)
	}
	st.owners, st.raw = nil, summary.Raw{Regions: rawRegions(2).Regions}
	s := newFakeSessions()
	s.sessions[auth.HashToken("tok-b")] = fakeSession{user: userB, expires: summaryNow.Add(time.Hour)}
	d := Deps{Sessions: s, Now: func() time.Time { return summaryNow }, Summary: st, SummaryCache: c}
	rec := getMap(NewRouter(d), []*http.Cookie{{Name: sessionCookieName, Value: "tok-b"}}, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"areaTexts":[]`) {
		t.Fatalf("u2 = %d %s", rec.Code, rec.Body)
	}
	if want := []string{"u2", "u2"}; !reflect.DeepEqual(st.owners, want) {
		t.Fatalf("owners = %v", st.owners)
	}
}
