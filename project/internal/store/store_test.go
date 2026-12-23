package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"lookout/internal/analytics"
)

func ev(id int64, class string, at time.Time) analytics.Event {
	return analytics.Event{ID: id, Type: analytics.LineCross, Time: at, SourceID: "s", TrackID: 1, Class: class, RuleID: "gate", Direction: "in"}
}

func TestRingOverflow(t *testing.T) {
	r := NewRing[int](4)
	for i := 1; i <= 10; i++ {
		r.Push(i)
	}
	got := r.Snapshot()
	if len(got) != 4 || got[0] != 7 || got[3] != 10 || r.Len() != 4 {
		t.Fatalf("%v", got)
	}
}

func TestRingConcurrent(t *testing.T) {
	r := NewRing[int](16)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				r.Push(i)
				_ = r.Snapshot()
			}
		}()
	}
	wg.Wait()
}

func TestRingZeroCapacityPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("очікувалась паніка (REQ-ERR-03)")
		}
	}()
	NewRing[int](0)
}

type sinkQ interface {
	EventSink
	Queryer
}

func contract(t *testing.T, s sinkQ) {
	ctx := context.Background()
	now := time.Now()
	for i := 1; i <= 5; i++ {
		cl := "person"
		if i%2 == 0 {
			cl = "car"
		}
		if err := s.Write(ctx, ev(int64(i), cl, now.Add(time.Duration(i)*time.Second))); err != nil {
			t.Fatal(err)
		}
	}
	collect := func(f Filter) (ids []int64) {
		if err := s.Query(ctx, f, func(e analytics.Event) error { ids = append(ids, e.ID); return nil }); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got := collect(Filter{}); len(got) != 5 || got[0] != 1 {
		t.Fatalf("усі: %v", got)
	}
	if got := collect(Filter{Class: "car"}); len(got) != 2 {
		t.Fatalf("клас: %v", got)
	}
	if got := collect(Filter{Limit: 2}); len(got) != 2 || got[0] != 4 || got[1] != 5 {
		t.Fatalf("limit: %v", got)
	}
	if got := collect(Filter{Since: now.Add(4 * time.Second)}); len(got) != 2 {
		t.Fatalf("since: %v", got)
	}
	if got := collect(Filter{Type: "zone_enter"}); len(got) != 0 {
		t.Fatalf("type: %v", got)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("повторний Close: %v", err)
	}
}

func TestMemorySinkContract(t *testing.T) { contract(t, NewMemorySink(100)) }

func openTemp(t *testing.T, batch int, iv time.Duration) *SQLiteSink {
	s, err := OpenSQLite(filepath.Join(t.TempDir(), "e.db"), batch, iv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSQLiteSinkContract(t *testing.T) { contract(t, openTemp(t, 50, time.Hour)) }

func TestLogSink(t *testing.T) {
	var s EventSink = LogSink{}
	if s.Write(context.Background(), ev(1, "person", time.Now())) != nil || s.Close() != nil {
		t.Fatal()
	}
}

func TestSQLiteBatching(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.db")
	s, err := OpenSQLite(path, 50, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 1010; i++ {
		s.Write(context.Background(), ev(int64(i), "person", time.Now()))
	}
	s.Close()
	if tx := s.Transactions(); tx > 25 || tx < 20 {
		t.Fatalf("транзакцій: %d (очікувалось ≈ 21)", tx)
	}
	s2, _ := OpenSQLite(path, 50, time.Hour)
	defer s2.Close()
	n := 0
	s2.Query(context.Background(), Filter{}, func(analytics.Event) error { n++; return nil })
	if n != 1010 {
		t.Fatalf("збережено %d із 1010 (flush при Close)", n)
	}
}

func TestMigrationKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	db, _ := sql.Open("sqlite", "file:"+path)
	v1, _ := migrationsFS.ReadFile("migrations/001_init.sql")
	for _, q := range []string{`CREATE TABLE schema_version (version INTEGER NOT NULL)`, string(v1),
		`INSERT INTO schema_version VALUES (1)`,
		`INSERT INTO events(id,type,time,source_id,track_id,class,frame_seq,confidence) VALUES (7,'zone_enter',1,'s',3,'person',9,0.8)`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s, err := OpenSQLite(path, 1, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got []analytics.Event
	s.Query(context.Background(), Filter{}, func(e analytics.Event) error { got = append(got, e); return nil })
	if len(got) != 1 || got[0].ID != 7 || got[0].Direction != "" || got[0].Class != "person" {
		t.Fatalf("%+v", got)
	}
}

func TestExportCSVAndJSON(t *testing.T) {
	m := NewMemorySink(10)
	for i := 1; i <= 3; i++ {
		m.Write(context.Background(), ev(int64(i), "person", time.Now()))
	}
	var b bytes.Buffer
	if err := WriteCSV(context.Background(), &b, m, Filter{}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(b.String(), "\xEF\xBB\xBFid,type") || strings.Count(b.String(), "\n") != 4 {
		t.Fatalf("CSV: %q", b.String())
	}
	b.Reset()
	if err := WriteJSON(context.Background(), &b, m, Filter{}); err != nil {
		t.Fatal(err)
	}
	var out []analytics.Event
	if err := json.Unmarshal(b.Bytes(), &out); err != nil || len(out) != 3 {
		t.Fatalf("JSON: %v %s", err, b.String())
	}
	b.Reset()
	WriteJSON(context.Background(), &b, NewMemorySink(1), Filter{})
	if b.String() != "[]" {
		t.Fatalf("порожній JSON: %q", b.String())
	}
}

func TestPurge(t *testing.T) {
	s := openTemp(t, 1, time.Hour)
	defer s.Close()
	now := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	s.Write(context.Background(), ev(1, "person", now.AddDate(0, 0, -10)))
	s.Write(context.Background(), ev(2, "person", now.AddDate(0, 0, -1)))
	n, err := s.Purge(context.Background(), now.AddDate(0, 0, -7))
	if err != nil || n != 1 {
		t.Fatalf("видалено %d, %v", n, err)
	}
}

func TestLostBatchIsLoggedAndCounted(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(old)
	s := openTemp(t, 50, time.Hour)
	defer s.Close()
	if _, err := s.db.Exec(`DROP TABLE events`); err != nil {
		t.Fatal(err)
	}
	s.Write(context.Background(), ev(1, "person", time.Now()))
	s.Flush()
	if s.WriteErrors() != 1 || !strings.Contains(buf.String(), "level=ERROR") {
		t.Fatalf("помилок %d, лог: %s", s.WriteErrors(), buf.String())
	}
}

func TestFilterByID(t *testing.T) {
	for name, s := range map[string]sinkQ{"memory": NewMemorySink(10), "sqlite": openTemp(t, 50, time.Hour)} {
		for i := int64(1); i <= 3; i++ {
			s.Write(context.Background(), ev(i, "person", time.Now()))
		}
		var ids []int64
		err := s.Query(context.Background(), Filter{ID: 2, Limit: 1}, func(e analytics.Event) error { ids = append(ids, e.ID); return nil })
		if err != nil || len(ids) != 1 || ids[0] != 2 {
			t.Fatalf("%s: %v %v", name, ids, err)
		}
		s.Close()
	}
}
