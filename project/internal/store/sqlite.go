package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite"

	"lookout/internal/analytics"
	"lookout/internal/errs"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_version (version INTEGER NOT NULL)`); err != nil {
		return err
	}
	var cur int
	if err := db.QueryRow(`SELECT COALESCE(MAX(version),0) FROM schema_version`).Scan(&cur); err != nil {
		return err
	}
	files, err := fs.Glob(migrationsFS, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)
	for _, f := range files {
		v, err := strconv.Atoi(strings.SplitN(strings.TrimPrefix(f, "migrations/"), "_", 2)[0])
		if err != nil {
			return fmt.Errorf("ім'я міграції %q: %w", f, err)
		}
		if v <= cur {
			continue
		}
		body, _ := migrationsFS.ReadFile(f)
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("міграція %s: %w", f, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_version(version) VALUES (?)`, v); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

type SQLiteSink struct {
	db       *sql.DB
	in       chan analytics.Event
	flushReq chan chan struct{}
	done     chan struct{}
	mu       sync.RWMutex
	closed   bool
	txs      atomic.Int64
	werrs    atomic.Int64
}

func OpenSQLite(path string, batch int, interval time.Duration) (*SQLiteSink, error) {
	if batch < 1 || interval <= 0 {
		return nil, fmt.Errorf("sqlite: batch ≥ 1 та interval > 0: %w", errs.ErrInvalidConfig)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("sqlite %q: %w", path, err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("sqlite %q: %w", path, err)
	}
	s := &SQLiteSink{db: db, in: make(chan analytics.Event, 4096), flushReq: make(chan chan struct{}), done: make(chan struct{})}
	go s.loop(batch, interval)
	return s, nil
}

func (s *SQLiteSink) loop(batch int, interval time.Duration) {
	defer close(s.done)
	buf := make([]analytics.Event, 0, batch)
	flush := func() {
		if len(buf) > 0 {
			if err := s.insert(buf); err != nil {
				s.werrs.Add(int64(len(buf)))
				slog.Error("sqlite: пакет подій втрачено", "count", len(buf), "err", err)
			}
			buf = buf[:0]
		}
	}
	tk := time.NewTicker(interval)
	defer tk.Stop()
	for {
		select {
		case e, ok := <-s.in:
			if !ok {
				flush()
				return
			}
			if buf = append(buf, e); len(buf) >= batch {
				flush()
			}
		case <-tk.C:
			flush()
		case ack := <-s.flushReq:
			for drained := false; !drained; {
				select {
				case e, ok := <-s.in:
					if !ok {
						drained = true
						break
					}
					buf = append(buf, e)
				default:
					drained = true
				}
			}
			flush()
			close(ack)
		}
	}
}

func (s *SQLiteSink) insert(evs []analytics.Event) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	st, err := tx.Prepare(`INSERT OR IGNORE INTO events
		(id,type,time,source_id,track_id,class,rule_id,direction,frame_seq,confidence,snapshot_path)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		tx.Rollback()
		return err
	}
	defer st.Close()
	for _, e := range evs {
		if _, err := st.Exec(e.ID, string(e.Type), e.Time.UnixNano(), e.SourceID, e.TrackID, e.Class, e.RuleID,
			e.Direction, e.FrameSeq, e.Confidence, e.SnapshotPath); err != nil {
			tx.Rollback()
			return err
		}
	}
	s.txs.Add(1)
	return tx.Commit()
}

func (s *SQLiteSink) Write(ctx context.Context, e analytics.Event) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return errors.New("sqlite: сховище закрито")
	}
	select {
	case s.in <- e:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *SQLiteSink) Flush() {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return
	}
	ack := make(chan struct{})
	select {
	case s.flushReq <- ack:
		<-ack
	case <-s.done:
	}
}

func (s *SQLiteSink) Transactions() int64 { return s.txs.Load() }

func (s *SQLiteSink) WriteErrors() int64 { return s.werrs.Load() }

func (s *SQLiteSink) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	close(s.in)
	s.mu.Unlock()
	<-s.done
	return s.db.Close()
}

func (s *SQLiteSink) Query(ctx context.Context, f Filter, fn func(analytics.Event) error) error {
	s.Flush()
	var where []string
	var args []any
	if f.ID != 0 {
		where, args = append(where, "id = ?"), append(args, f.ID)
	}
	if !f.Since.IsZero() {
		where, args = append(where, "time >= ?"), append(args, f.Since.UnixNano())
	}
	if f.Class != "" {
		where, args = append(where, "class = ? COLLATE NOCASE"), append(args, f.Class)
	}
	if f.Type != "" {
		where, args = append(where, "type = ?"), append(args, f.Type)
	}
	if f.Source != "" {
		where, args = append(where, "source_id = ?"), append(args, f.Source)
	}
	w := ""
	if len(where) > 0 {
		w = " WHERE " + strings.Join(where, " AND ")
	}
	const cols = `id,type,time,source_id,track_id,class,rule_id,direction,frame_seq,confidence,snapshot_path`
	q := `SELECT ` + cols + ` FROM events` + w + ` ORDER BY id ASC`
	if f.Limit > 0 {
		q = `SELECT * FROM (SELECT ` + cols + ` FROM events` + w + ` ORDER BY id DESC LIMIT ?) ORDER BY id ASC`
		args = append(args, f.Limit)
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var e analytics.Event
		var typ string
		var ns int64
		if err := rows.Scan(&e.ID, &typ, &ns, &e.SourceID, &e.TrackID, &e.Class, &e.RuleID, &e.Direction,
			&e.FrameSeq, &e.Confidence, &e.SnapshotPath); err != nil {
			return err
		}
		e.Type, e.Time = analytics.EventType(typ), time.Unix(0, ns)
		if err := fn(e); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *SQLiteSink) Purge(ctx context.Context, before time.Time) (int64, error) {
	s.Flush()
	r, err := s.db.ExecContext(ctx, `DELETE FROM events WHERE time < ?`, before.UnixNano())
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}
