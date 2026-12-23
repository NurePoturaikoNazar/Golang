package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/errs"
	"lookout/internal/pipeline"
	"lookout/internal/store"
	"lookout/web"
)

type Server struct {
	Mgr       *pipeline.Manager
	Store     store.Queryer
	Hub       *Hub
	Rules     *analytics.RuleSet
	RulesPath string
	Token     string
	Log       *slog.Logger

	AlarmTypes []analytics.EventType
	Snapshots  bool
}

type apiErr struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, apiErr{Error: msg, Code: code})
}

func (s *Server) failErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, pipeline.ErrNotFound):
		fail(w, 404, "not_found", err.Error())
	case errors.Is(err, errs.ErrInvalidRule):
		fail(w, 422, "invalid_rule", err.Error())
	case errors.Is(err, errs.ErrInvalidConfig), errors.Is(err, errs.ErrModelNotLoaded):
		fail(w, 422, "invalid_config", err.Error())
	case errors.Is(err, errs.ErrSourceUnavailable):
		fail(w, 502, "source_unavailable", err.Error())
	default:
		s.Log.Error("внутрішня помилка", "err", err)
		fail(w, 500, "internal", "внутрішня помилка сервера")
	}
}

func (s *Server) Handler() http.Handler {
	if s.Log == nil {
		s.Log = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/sources", s.listSources)
	mux.HandleFunc("POST /api/sources", s.addSource)
	mux.HandleFunc("DELETE /api/sources/{id}", s.delSource)
	mux.HandleFunc("GET /api/events", s.listEvents)
	mux.HandleFunc("GET /api/events/stream", s.sse)
	mux.HandleFunc("GET /api/events/{id}", s.getEvent)
	mux.HandleFunc("GET /api/events/{id}/snapshot", s.snapshot)
	mux.HandleFunc("GET /api/alarm", s.alarm)
	mux.HandleFunc("GET /api/stats", s.stats)
	mux.HandleFunc("GET /api/zones", s.getZones)
	mux.HandleFunc("PUT /api/zones", s.putZones)
	mux.HandleFunc("GET /api/heatmap/{name}", s.heatmap)
	mux.HandleFunc("GET /streams/{name}", s.mjpeg)
	sub, _ := fs.Sub(web.FS, ".")
	mux.Handle("GET /", http.FileServerFS(sub))
	return s.localOnly(s.auth(mux))
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Token != "" && (strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/streams/")) {
			got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.Token)) != 1 {
				fail(w, 401, "unauthorized", "потрібен заголовок Authorization: Bearer <токен>")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Token == "" {
			if !isLocalHost(r.Host) {
				fail(w, 403, "forbidden_host", "без токена дозволено лише звернення до localhost")
				return
			}
			if o := r.Header.Get("Origin"); o != "" && !strings.EqualFold(o, "http://"+r.Host) {
				fail(w, 403, "forbidden_origin", "запити з інших сайтів заборонено")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func isLocalHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopback(addr string) bool {
	_, _, err := net.SplitHostPort(addr)
	return err == nil && isLocalHost(addr)
}

func (s *Server) Serve(ctx context.Context, addr string) error {
	if !isLoopback(addr) && s.Token == "" {
		return fmt.Errorf("адреса %s не локальна: задайте LOOKOUT_TOKEN: %w", addr, errs.ErrInvalidConfig)
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("не вдалося слухати %s (порт зайнятий?): %w", addr, err)
	}
	streamCtx, stopStreams := context.WithCancel(context.Background())
	defer stopStreams()
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second,
		BaseContext: func(net.Listener) context.Context { return streamCtx }}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	s.Log.Info("сервер запущено", "addr", "http://"+ln.Addr().String())
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	stopStreams()
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		srv.Close()
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) listSources(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.Mgr.Stats().Sources)
}

func (s *Server) addSource(w http.ResponseWriter, r *http.Request) {
	var body struct{ ID, Spec string }
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16))
	if err := dec.Decode(&body); err != nil || strings.TrimSpace(body.Spec) == "" {
		fail(w, 400, "bad_request", `очікується JSON {"spec": "...", "id": "..."}`)
		return
	}
	src, err := s.Mgr.Add(body.ID, body.Spec)
	if err != nil {
		s.failErr(w, err)
		return
	}
	writeJSON(w, 201, src.Stats())
}

func (s *Server) delSource(w http.ResponseWriter, r *http.Request) {
	if err := s.Mgr.Remove(r.PathValue("id")); err != nil {
		s.failErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func parseSince(v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	if d, err := time.ParseDuration(v); err == nil {
		return time.Now().Add(-d), nil
	}
	return time.Parse(time.RFC3339, v)
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since, err := parseSince(q.Get("since"))
	if err != nil {
		fail(w, 400, "bad_request", "since: очікується тривалість (1h) або RFC3339")
		return
	}
	limit := 0
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 0 {
			fail(w, 400, "bad_request", "limit: очікується невід'ємне ціле")
			return
		}
	} else if q.Get("format") != "csv" {
		limit = 100
	}
	f := store.Filter{Since: since, Class: q.Get("class"), Type: q.Get("type"), Source: q.Get("source"), Limit: limit}
	switch format := q.Get("format"); format {
	case "", "json":
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		err = store.WriteJSON(r.Context(), w, s.Store, f)
	case "csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="events.csv"`)
		err = store.WriteCSV(r.Context(), w, s.Store, f)
	default:
		fail(w, 400, "bad_request", "format: json або csv")
		return
	}
	if err != nil {
		s.Log.Warn("експорт подій перервано", "err", err)
	}
}

func (s *Server) findEvent(w http.ResponseWriter, r *http.Request) *analytics.Event {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id == 0 {
		fail(w, 400, "bad_request", "id події має бути ненульовим числом")
		return nil
	}
	var got *analytics.Event
	err = s.Store.Query(r.Context(), store.Filter{ID: id, Limit: 1}, func(e analytics.Event) error {
		got = &e
		return nil
	})
	if err != nil {
		s.failErr(w, err)
		return nil
	}
	if got == nil {
		fail(w, 404, "not_found", "подію не знайдено")
	}
	return got
}

func (s *Server) getEvent(w http.ResponseWriter, r *http.Request) {
	if e := s.findEvent(w, r); e != nil {
		writeJSON(w, 200, e)
	}
}

func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	e := s.findEvent(w, r)
	if e == nil {
		return
	}
	var b []byte
	err := os.ErrNotExist
	if e.SnapshotPath != "" {
		b, err = os.ReadFile(e.SnapshotPath)
	}
	if errors.Is(err, os.ErrNotExist) {
		fail(w, 404, "not_found", "для цієї події немає знімка")
		return
	}
	if err != nil {
		s.failErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

func (s *Server) alarm(w http.ResponseWriter, r *http.Request) {
	types := s.AlarmTypes
	if types == nil {
		types = []analytics.EventType{}
	}
	writeJSON(w, 200, map[string]any{"types": types, "snapshots": s.Snapshots})
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.Mgr.Stats()) }

func (s *Server) getZones(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.Rules.Get()) }

func (s *Server) putZones(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		fail(w, 400, "bad_request", "не вдалося прочитати тіло запиту")
		return
	}
	rules, err := analytics.ParseRules(data)
	if err != nil {
		s.failErr(w, err)
		return
	}
	if s.RulesPath != "" {
		if err := os.WriteFile(s.RulesPath, data, 0o644); err != nil {
			s.failErr(w, err)
			return
		}
	}
	s.Rules.Set(rules)
	writeJSON(w, 200, rules)
}

func (s *Server) heatmap(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	id, ext, _ := strings.Cut(name, ".")
	src, err := s.Mgr.Get(id)
	if err != nil {
		s.failErr(w, err)
		return
	}
	switch ext {
	case "png":
		w.Header().Set("Content-Type", "image/png")
		_ = src.Heatmap().WritePNG(w, 16)
	case "json", "":
		writeJSON(w, 200, src.Heatmap().Snapshot())
	default:
		fail(w, 400, "bad_request", "очікується {id}.png або {id}.json")
	}
}

func (s *Server) mjpeg(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutSuffix(r.PathValue("name"), ".mjpeg")
	if !ok {
		fail(w, 404, "not_found", "очікується /streams/{id}.mjpeg")
		return
	}
	src, err := s.Mgr.Get(id)
	if err != nil {
		s.failErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=frame")
	w.Header().Set("Cache-Control", "no-store")
	fl, _ := w.(http.Flusher)
	lt := src.Latest()
	lt.AddViewer()
	defer lt.RemoveViewer()
	var last int64
	for {
		b, seq, err := lt.Wait(r.Context(), last)
		if err != nil {
			return
		}
		last = seq
		if _, err := fmt.Fprintf(w, "--frame\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(b)); err != nil {
			return
		}
		if _, err := w.Write(b); err != nil {
			return
		}
		if _, err := io.WriteString(w, "\r\n"); err != nil {
			return
		}
		if fl != nil {
			fl.Flush()
		}
	}
}

func (s *Server) sse(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "internal", "потік не підтримується")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	last, _ := strconv.ParseInt(r.Header.Get("Last-Event-ID"), 10, 64)
	ch, unsub := s.Hub.Subscribe()
	defer unsub()
	send := func(e analytics.Event) bool {
		if e.ID <= last {
			return true
		}
		last = e.ID
		b, _ := json.Marshal(e)
		_, err := fmt.Fprintf(w, "id: %d\nevent: event\ndata: %s\n\n", e.ID, b)
		return err == nil
	}
	fmt.Fprint(w, "retry: 2000\n\n")
	for _, e := range s.Hub.Since(last) {
		if !send(e) {
			return
		}
	}
	fl.Flush()
	tk := time.NewTicker(time.Second)
	defer tk.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, ok := <-ch:
			if !ok || !send(e) {
				return
			}
		case <-tk.C:
			b, _ := json.Marshal(s.Mgr.Stats())
			if _, err := fmt.Fprintf(w, "event: stats\ndata: %s\n\n", b); err != nil {
				return
			}
		}
		fl.Flush()
	}
}
