package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/capture"
	"lookout/internal/detect"
	"lookout/internal/errs"
	"lookout/internal/pipeline"
	"lookout/internal/store"
	"lookout/internal/track"
)

type fixture struct {
	srv *Server
	ts  *httptest.Server
	mem *store.MemorySink
	mgr *pipeline.Manager
	hub *Hub
}

func setup(t *testing.T, token string) *fixture {
	mem := store.NewMemorySink(100)
	hub := NewHub(100)
	rules := analytics.NewRuleSet(nil)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mgr, err := pipeline.NewManager(context.Background(), pipeline.Config{Workers: 1, Log: log, Rules: rules,
		Sinks:       []store.EventSink{mem, hub},
		NewDetector: func() (detect.Detector, error) { return &detect.MockDetector{}, nil },
		NewTracker:  func() track.Tracker { return track.MustNewTracker(track.DefaultConfig()) }})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Mgr: mgr, Store: mem, Hub: hub, Rules: rules, Token: token, Log: log}
	f := &fixture{srv: s, ts: httptest.NewServer(s.Handler()), mem: mem, mgr: mgr, hub: hub}
	t.Cleanup(func() { f.ts.Close(); mgr.Close() })
	return f
}

func (f *fixture) do(t *testing.T, method, path, body string, hdr ...string) (int, string) {
	req, _ := http.NewRequest(method, f.ts.URL+path, strings.NewReader(body))
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func wantErr(t *testing.T, status int, body string, wantStatus int, code string) {
	t.Helper()
	var e apiErr
	if status != wantStatus || json.Unmarshal([]byte(body), &e) != nil || e.Code != code || e.Error == "" {
		t.Fatalf("очікувалось %d/%s, отримано %d %s", wantStatus, code, status, body)
	}
}

func TestSourcesAPI(t *testing.T) {
	f := setup(t, "")
	st, b := f.do(t, "POST", "/api/sources", `{"id":"cam","spec":"synthetic:fps=10"}`)
	if st != 201 || !strings.Contains(b, `"source_id":"cam"`) {
		t.Fatal(st, b)
	}
	st, b = f.do(t, "GET", "/api/sources", "")
	if st != 200 || !strings.Contains(b, `"cam"`) {
		t.Fatal(st, b)
	}
	st, b = f.do(t, "POST", "/api/sources", `не json`)
	wantErr(t, st, b, 400, "bad_request")
	st, b = f.do(t, "POST", "/api/sources", `{"spec":"dragon://x"}`)
	wantErr(t, st, b, 422, "invalid_config")
	st, b = f.do(t, "DELETE", "/api/sources/nope", "")
	wantErr(t, st, b, 404, "not_found")
	if st, _ = f.do(t, "DELETE", "/api/sources/cam", ""); st != 204 {
		t.Fatal(st)
	}
}

func TestEventsAPI(t *testing.T) {
	f := setup(t, "")
	for i := int64(1); i <= 3; i++ {
		f.mem.Write(context.Background(), analytics.Event{ID: i, Type: analytics.LineCross, Time: time.Now(), Class: "person", SourceID: "s"})
	}
	st, b := f.do(t, "GET", "/api/events?class=person&limit=2", "")
	var evs []analytics.Event
	if st != 200 || json.Unmarshal([]byte(b), &evs) != nil || len(evs) != 2 {
		t.Fatal(st, b)
	}
	st, b = f.do(t, "GET", "/api/events?format=csv", "")
	if st != 200 || !strings.HasPrefix(b, "\xEF\xBB\xBFid,type") {
		t.Fatal(st, b)
	}
	if st, b = f.do(t, "GET", "/api/events/2", ""); st != 200 || !strings.Contains(b, `"id":2`) {
		t.Fatal(st, b)
	}
	st, b = f.do(t, "GET", "/api/events/99", "")
	wantErr(t, st, b, 404, "not_found")
	st, b = f.do(t, "GET", "/api/events?since=вчора", "")
	wantErr(t, st, b, 400, "bad_request")
	st, b = f.do(t, "GET", "/api/events?limit=-1", "")
	wantErr(t, st, b, 400, "bad_request")
	st, b = f.do(t, "GET", "/api/events?format=xml", "")
	wantErr(t, st, b, 400, "bad_request")
	st, b = f.do(t, "GET", "/api/events/abc", "")
	wantErr(t, st, b, 400, "bad_request")
}

func TestStatsAndZonesAPI(t *testing.T) {
	f := setup(t, "")
	if st, b := f.do(t, "GET", "/api/stats", ""); st != 200 || !strings.Contains(b, `"goroutines"`) {
		t.Fatal(st, b)
	}
	good := `{"lines":[{"id":"gate","a":[0,0],"b":[10,10]}]}`
	if st, b := f.do(t, "PUT", "/api/zones", good); st != 200 {
		t.Fatal(st, b)
	}
	if st, b := f.do(t, "GET", "/api/zones", ""); st != 200 || !strings.Contains(b, "gate") {
		t.Fatal(st, b)
	}
	st, b := f.do(t, "PUT", "/api/zones", `{"zones":[{"id":"z","polygon":[[0,0],[1,1]]}]}`)
	wantErr(t, st, b, 422, "invalid_rule")
	if len(f.srv.Rules.Get().Lines) != 1 {
		t.Fatal("невалідні правила не мають замінювати чинні")
	}
}

func TestHeatmapAndStreamErrors(t *testing.T) {
	f := setup(t, "")
	st, b := f.do(t, "GET", "/api/heatmap/nope.png", "")
	wantErr(t, st, b, 404, "not_found")
	st, b = f.do(t, "GET", "/streams/nope.mjpeg", "")
	wantErr(t, st, b, 404, "not_found")
	st, b = f.do(t, "GET", "/streams/nope.avi", "")
	wantErr(t, st, b, 404, "not_found")
	f.do(t, "POST", "/api/sources", `{"id":"c","spec":"synthetic:fps=10"}`)
	if st, _ := f.do(t, "GET", "/api/heatmap/c.json", ""); st != 200 {
		t.Fatal(st)
	}
	if st, b := f.do(t, "GET", "/api/heatmap/c.png", ""); st != 200 || !strings.HasPrefix(b, "\x89PNG") {
		t.Fatal(st)
	}
	st, b = f.do(t, "GET", "/api/heatmap/c.gif", "")
	wantErr(t, st, b, 400, "bad_request")
}

func TestWebUIServed(t *testing.T) {
	f := setup(t, "")
	if st, b := f.do(t, "GET", "/", ""); st != 200 || !strings.Contains(b, "Lookout") {
		t.Fatal(st, b)
	}
}

func TestMJPEG(t *testing.T) {
	f := setup(t, "")
	f.do(t, "POST", "/api/sources", `{"id":"c","spec":"synthetic:fps=20"}`)
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", f.ts.URL+"/streams/c.mjpeg", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "multipart/x-mixed-replace") {
		t.Fatal(ct)
	}
	br := bufio.NewReader(resp.Body)
	var sawJPEG bool
	for i := 0; i < 20 && !sawJPEG; i++ {
		line, _ := br.ReadString('\n')
		sawJPEG = strings.Contains(line, "image/jpeg")
	}
	if !sawJPEG {
		t.Fatal("кадр JPEG не отримано")
	}
	src, _ := f.mgr.Get("c")
	cancel()
	resp.Body.Close()
	deadline := time.Now().Add(2 * time.Second)
	for src.Latest().ViewersForTest() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if src.Latest().ViewersForTest() != 0 {
		t.Fatal("глядач не знятий після відключення клієнта")
	}
}

func TestSSEAndLastEventID(t *testing.T) {
	f := setup(t, "")
	ev := func(id int64) analytics.Event {
		return analytics.Event{ID: id, Type: analytics.ZoneEnter, Time: time.Now(), Class: "person"}
	}
	f.hub.Write(context.Background(), ev(1))
	f.hub.Write(context.Background(), ev(2))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", f.ts.URL+"/api/events/stream", nil)
	req.Header.Set("Last-Event-ID", "1")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lines := make(chan string, 100)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	waitFor := func(prefix string, within time.Duration) string {
		t.Helper()
		tm := time.After(within)
		for {
			select {
			case l := <-lines:
				if strings.HasPrefix(l, prefix) {
					return l
				}
			case <-tm:
				t.Fatalf("не дочекались %q", prefix)
			}
		}
	}
	if l := waitFor("id: ", time.Second); l != "id: 2" {
		t.Fatalf("очікувалась лише подія 2: %s", l)
	}
	start := time.Now()
	f.hub.Write(context.Background(), ev(3))
	waitFor("id: 3", time.Second)
	if time.Since(start) > 500*time.Millisecond {
		t.Fatal("затримка події > 500 мс")
	}
	waitFor("event: stats", 2500*time.Millisecond)
}

func TestAuth(t *testing.T) {
	f := setup(t, "s3cret")
	st, b := f.do(t, "GET", "/api/stats", "")
	wantErr(t, st, b, 401, "unauthorized")
	if st, _ := f.do(t, "GET", "/api/stats", "", "Authorization", "Bearer s3cret"); st != 200 {
		t.Fatal(st)
	}
	if st, _ := f.do(t, "GET", "/", ""); st != 200 {
		t.Fatal("статика має бути відкрита")
	}
}

func TestServeLifecycle(t *testing.T) {
	f := setup(t, "")
	s := f.srv
	if err := s.Serve(context.Background(), "0.0.0.0:0"); err == nil || !strings.Contains(err.Error(), "LOOKOUT_TOKEN") {
		t.Fatalf("не-локальна адреса без токена: %v", err)
	}
	errors := func(err error) bool {
		return err != nil && strings.Contains(err.Error(), errs.ErrInvalidConfig.Error())
	}
	if !errors(s.Serve(context.Background(), "0.0.0.0:0")) {
		t.Fatal("очікувався ErrInvalidConfig")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, "127.0.0.1:18089") }()
	time.Sleep(200 * time.Millisecond)
	if err := (&Server{Mgr: f.mgr, Store: f.mem, Hub: f.hub, Rules: f.srv.Rules}).Serve(context.Background(), "127.0.0.1:18089"); err == nil {
		t.Fatal("порт зайнятий має давати помилку")
	}

	resp, err := http.Get("http://127.0.0.1:18089/api/events/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil || time.Since(start) > 3*time.Second {
			t.Fatalf("завершення: %v за %v", err, time.Since(start))
		}
	case <-time.After(6 * time.Second):
		t.Fatal("сервер не завершився за 6 с")
	}
}

func TestUnavailableSourceIs502(t *testing.T) {
	mem := store.NewMemorySink(10)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mgr, err := pipeline.NewManager(context.Background(), pipeline.Config{Workers: 1, Log: log, Rules: analytics.NewRuleSet(nil),
		Sinks:       []store.EventSink{mem},
		NewDetector: func() (detect.Detector, error) { return &detect.MockDetector{}, nil },
		NewTracker:  func() track.Tracker { return track.MustNewTracker(track.DefaultConfig()) },
		OpenSource: func(spec, id string) (capture.Source, error) {
			return nil, fmt.Errorf("камера: %w", errs.ErrSourceUnavailable)
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer mgr.Close()
	s := &Server{Mgr: mgr, Store: mem, Hub: NewHub(10), Rules: analytics.NewRuleSet(nil), Log: log}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	f := &fixture{srv: s, ts: ts, mem: mem, mgr: mgr}
	st, b := f.do(t, "POST", "/api/sources", `{"spec":"cam:0"}`)
	wantErr(t, st, b, 502, "source_unavailable")
}

func TestForeignSitesRejected(t *testing.T) {
	f := setup(t, "")
	body := `{"id":"evil","spec":"synthetic:fps=1"}`
	for _, o := range []string{"https://evil.example", "null", "http://127.0.0.1:1"} {
		st, b := f.do(t, "POST", "/api/sources", body, "Origin", o)
		wantErr(t, st, b, 403, "forbidden_origin")
	}
	if n := len(f.mgr.Sources()); n != 0 {
		t.Fatalf("джерел додано: %d", n)
	}
	if st, b := f.do(t, "POST", "/api/sources", body, "Origin", f.ts.URL); st != 201 {
		t.Fatal(st, b)
	}
	for host, want := range map[string]int{"evil.example:8080": 403, "localhost:8080": 200, "[::1]:8080": 200, "127.0.0.1": 200} {
		r := httptest.NewRequest("GET", "/api/stats", nil)
		r.Host = host
		w := httptest.NewRecorder()
		f.srv.Handler().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d замість %d", host, w.Code, want)
		}
	}
}

func TestSnapshotAndAlarmAPI(t *testing.T) {
	f := setup(t, "")
	if st, b := f.do(t, "GET", "/api/alarm", ""); st != 200 || !strings.Contains(b, `"types":[]`) {
		t.Fatal(st, b)
	}
	f.srv.AlarmTypes = []analytics.EventType{analytics.ZoneEnter}
	if st, b := f.do(t, "GET", "/api/alarm", ""); st != 200 || !strings.Contains(b, `"zone_enter"`) {
		t.Fatal(st, b)
	}
	path := filepath.Join(t.TempDir(), "1.jpg")
	if err := os.WriteFile(path, []byte("jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	for id, p := range map[int64]string{1: path, 2: "", 3: path + ".gone"} {
		f.mem.Write(context.Background(), analytics.Event{ID: id, SnapshotPath: p})
	}
	if st, b := f.do(t, "GET", "/api/events/1/snapshot", ""); st != 200 || b != "jpeg" {
		t.Fatal(st, b)
	}
	for _, id := range []string{"2", "3", "99"} {
		st, b := f.do(t, "GET", "/api/events/"+id+"/snapshot", "")
		wantErr(t, st, b, 404, "not_found")
	}
}
