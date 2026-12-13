package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(t *testing.T, srv string, args ...string) (code int, out, errOut string) {
	var o, e bytes.Buffer
	code = Main(args, &o, &e, func(k string) string {
		if k == "LOOKOUT_SERVER" {
			return srv
		}
		return ""
	})
	return code, o.String(), e.String()
}

func fake(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/sources", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"source_id":"cam1","spec":"synthetic","status":"running","capture_fps":15}]`))
	})
	mux.HandleFunc("POST /api/sources", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(201)
		w.Write([]byte(`{"source_id":"cam1","spec":"synthetic"}`))
	})
	mux.HandleFunc("DELETE /api/sources/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		w.Write([]byte(`{"error":"джерело не знайдено","code":"not_found"}`))
	})
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("format") == "csv" {
			w.Write([]byte("id,type\n1,line_cross\n"))
			return
		}
		w.Write([]byte(`[{"id":1,"type":"line_cross","time":"2026-01-01T10:00:00Z","source_id":"cam1","track_id":3,"class":"person","rule_id":"gate","direction":"in"}]`))
	})
	mux.HandleFunc("GET /api/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"total":{"source_id":"total","status":"running","lines":[{"line_id":"gate","class":"person","in":2,"out":1}]},"sources":[],"goroutines":9}`))
	})
	mux.HandleFunc("PUT /api/zones", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(422)
		w.Write([]byte(`{"error":"zones[0].id порожній","code":"invalid_rule"}`))
	})
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func TestUnknownCommand(t *testing.T) {
	code, _, e := run(t, "", "dance")
	if code != 2 || !strings.Contains(e, "lookout --help") {
		t.Fatal(code, e)
	}
}

func TestHelp(t *testing.T) {
	code, o, _ := run(t, "", "--help")
	if code != 0 || !strings.Contains(o, "Приклади") {
		t.Fatal(code, o)
	}
	code, o, _ = run(t, "", "events", "--help")
	if code != 0 || !strings.Contains(o, "--format") {
		t.Fatal(code, o)
	}
}

func TestServerDown(t *testing.T) {
	code, _, e := run(t, "http://127.0.0.1:1", "stats")
	if code != 3 || !strings.Contains(e, "не відповідає. Запустіть `lookout run`.") || strings.Contains(e, "goroutine") {
		t.Fatal(code, e)
	}
}

func TestUserErrors(t *testing.T) {
	s := fake(t)
	code, _, e := run(t, s.URL, "source", "rm", "nope")
	if code != 1 || !strings.Contains(e, "не знайдено") {
		t.Fatal(code, e)
	}
	bad := filepath.Join(t.TempDir(), "z.json")
	os.WriteFile(bad, []byte(`{}`), 0o644)
	code, _, e = run(t, s.URL, "zones", "set", bad)
	if code != 1 || !strings.Contains(e, "invalid_rule") {
		t.Fatal(code, e)
	}
	code, _, e = run(t, s.URL, "zones", "set", filepath.Join(t.TempDir(), "немає.json"))
	if code != 1 || !strings.Contains(e, "не вдалося прочитати файл") {
		t.Fatal(code, e)
	}
}

func TestCommandsHappyPath(t *testing.T) {
	s := fake(t)
	if code, o, _ := run(t, s.URL, "source", "add", "synthetic", "--id", "cam1"); code != 0 || !strings.Contains(o, "cam1") {
		t.Fatal(code, o)
	}
	if code, o, _ := run(t, s.URL, "source", "list"); code != 0 || !strings.Contains(o, "running") {
		t.Fatal(code, o)
	}
	if code, o, _ := run(t, s.URL, "events", "--class", "person"); code != 0 || !strings.Contains(o, "line_cross") || !strings.Contains(o, "in") {
		t.Fatal(code, o)
	}
	if code, o, _ := run(t, s.URL, "events", "--format", "csv"); code != 0 || !strings.HasPrefix(o, "id,type") {
		t.Fatal(code, o)
	}
	if code, o, _ := run(t, s.URL, "stats"); code != 0 || !strings.Contains(o, "in=2 out=1") {
		t.Fatal(code, o)
	}
	if code, o, _ := run(t, "", "completion", "bash"); code != 0 || !strings.Contains(o, "complete -F _lookout") {
		t.Fatal(code, o)
	}
	if code, o, _ := run(t, "", "version"); code != 0 || !strings.Contains(o, Version) {
		t.Fatal(code, o)
	}
	if code, _, _ := run(t, s.URL, "events", "--format", "xml"); code != 2 {
		t.Fatal("невідомий формат має давати код 2")
	}
}
