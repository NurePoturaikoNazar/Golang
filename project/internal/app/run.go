package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"lookout/internal/alarm"
	"lookout/internal/analytics"
	"lookout/internal/config"
	"lookout/internal/detect"
	"lookout/internal/errs"
	"lookout/internal/pipeline"
	"lookout/internal/server"
	"lookout/internal/store"
	"lookout/internal/track"
)

const defaultZones = `{"lines":[{"id":"gate","a":[320,0],"b":[320,480]}],"zones":[{"id":"zone-a","polygon":[[400,300],[620,300],[620,460],[400,460]],"dwell_seconds":3}]}`

func runUsage(w io.Writer) {
	fmt.Fprint(w, "lookout run [--config lookout.yaml] [прапорці]\n\nЗапускає сервер і пайплайн. Пріоритет: прапорець → LOOKOUT_<ІМ'Я> → файл → типове.\n\nПрапорці:\n  --config           файл конфігурації (типово lookout.yaml, якщо існує)\n  --print-config     показати ефективну конфігурацію з походженням значень\n")
	for _, k := range config.Keys {
		fmt.Fprintf(w, "  --%-20s %s (типово %q)\n", k.Name, k.Usage, k.Default)
	}
	fmt.Fprint(w, "\nПриклад:\n  lookout run --sources synthetic --demo-panic-on-frame 100\n")
}

func Run(args []string, stdout, stderr io.Writer) int {
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "-help" {
			runUsage(stdout)
			return 0
		}
	}
	cfg, err := config.LoadOS(args)
	if err != nil {
		fmt.Fprintln(stderr, "помилка:", err)
		return 1
	}
	if cfg.Print {
		fmt.Fprint(stdout, cfg.String())
		return 0
	}
	log := newLogger(cfg, stderr)
	slog.SetDefault(log)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := serve(ctx, cfg, log); err != nil {
		fmt.Fprintln(stderr, "помилка:", err)
		return 1
	}
	return 0
}

func newLogger(cfg *config.Config, w io.Writer) *slog.Logger {
	var lvl slog.Level
	_ = lvl.UnmarshalText([]byte(cfg.Str("log-level")))
	opts := &slog.HandlerOptions{Level: lvl}
	if cfg.Str("log-format") == "json" {
		return slog.New(slog.NewJSONHandler(w, opts))
	}
	return slog.New(slog.NewTextHandler(w, opts))
}

func loadRules(cfg *config.Config) (*analytics.Rules, error) {
	path := cfg.Str("zones")
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && cfg.Source("zones") == "за замовчуванням" {
		return analytics.ParseRules([]byte(defaultZones))
	}
	if err != nil {
		return nil, fmt.Errorf("файл правил %q: %v: %w", path, err, errs.ErrInvalidConfig)
	}
	r, err := analytics.ParseRules(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

func detectorFactory(cfg *config.Config, f detect.Filter, log *slog.Logger) (func() (detect.Detector, error), error) {
	device := cfg.Str("device")
	size := cfg.Int("imgsz")
	if model := cfg.Str("model"); model != "" {
		d, err := detect.NewYOLODetector(model, device, size, f)
		if err != nil {
			return nil, err
		}
		d.Close()
		return func() (detect.Detector, error) { return detect.NewYOLODetector(model, device, size, f) }, nil
	}
	log.Warn("модель не задана: використовується MockDetector (детекції з синтетичної сцени)")
	panicOn := cfg.Int("demo-panic-on-frame")
	return func() (detect.Detector, error) {
		m := &detect.MockDetector{}
		m.Filter = f
		if panicOn >= 0 {
			m.PanicOn = map[int64]bool{int64(panicOn): true}
		}
		return m, nil
	}, nil
}

func serve(ctx context.Context, cfg *config.Config, log *slog.Logger) error {
	filter, err := detect.NewFilter(cfg.List("classes"), cfg.Float("conf"), cfg.Float("nms"))
	if err != nil {
		return err
	}
	rules, err := loadRules(cfg)
	if err != nil {
		return err
	}
	newDet, err := detectorFactory(cfg, filter, log)
	if err != nil {
		return err
	}
	tcfg := track.Config{MaxAge: cfg.Int("max-age"), MinHits: cfg.Int("min-hits"), IoUThreshold: cfg.Float("iou"),
		HighConf: max(filter.Conf, 0.5), LowConf: 0.1}
	newTracker := func() track.Tracker {
		if cfg.Str("tracker") == "bytetrack" {
			t, _ := track.NewByteTrack(tcfg)
			return t
		}
		return track.MustNewTracker(tcfg)
	}
	if err := tcfg.Validate(); err != nil {
		return err
	}

	alarmTypes, err := alarm.ParseTypes(cfg.List("alarm-on"))
	if err != nil {
		return err
	}

	mem := store.NewMemorySink(1000)
	hub := server.NewHub(1000)
	sinks := []store.EventSink{mem, hub}
	var query store.Queryer = mem
	var sqlite *store.SQLiteSink
	if db := cfg.Str("db"); db != "" {
		if sqlite, err = store.OpenSQLite(db, 50, time.Second); err != nil {
			return err
		}
		sinks, query = append(sinks, sqlite), sqlite
	}
	if u := cfg.Str("webhook"); u != "" {
		wh, err := alarm.NewWebhook(u, alarmTypes, log)
		if err != nil {
			return err
		}
		sinks = append(sinks, wh)
	}
	if cfg.Str("log-level") == "debug" {
		sinks = append(sinks, store.LogSink{Log: log})
	}

	rs := analytics.NewRuleSet(rules)
	workers := cfg.Int("workers")
	if workers < 1 {
		workers = max(1, runtime.NumCPU()/2)
	}
	detect.SetThreads(workers)
	mgr, err := pipeline.NewManager(ctx, pipeline.Config{
		Workers: cfg.Int("workers"), QueueSize: cfg.Int("queue"), NewDetector: newDet, NewTracker: newTracker,
		Rules: rs, Sinks: sinks, HeatmapN: cfg.Int("heatmap"), Hysteresis: cfg.Float("hysteresis"),
		SnapshotDir: cfg.Str("snapshots"), NoBehavior: cfg.Str("behavior") == "off", SpeedLimit: cfg.Float("speed-limit"),
		Privacy: cfg.Str("privacy") == "on", Log: log})
	if err != nil {
		for _, s := range sinks {
			s.Close()
		}
		return err
	}
	defer func() {
		if err := mgr.Close(); err != nil {
			log.Warn("закриття sinks", "err", err)
		}
		log.Info("зупинено")
	}()
	for _, spec := range cfg.List("sources") {
		if _, err := mgr.Add("", spec); err != nil {
			return err
		}
	}
	if sqlite != nil && cfg.Int("retention-days") > 0 {
		go retention(ctx, sqlite, time.Duration(cfg.Int("retention-days"))*24*time.Hour, cfg.Str("snapshots"), log)
	}
	srv := &server.Server{Mgr: mgr, Store: query, Hub: hub, Rules: rs, Token: cfg.Str("token"), Log: log,
		AlarmTypes: alarmTypes, Snapshots: cfg.Str("snapshots") != ""}
	if cfg.Source("zones") != "за замовчуванням" {
		srv.RulesPath = cfg.Str("zones")
	}
	return srv.Serve(ctx, cfg.Str("listen"))
}

func retention(ctx context.Context, s *store.SQLiteSink, ttl time.Duration, snapshots string, log *slog.Logger) {
	purge := func() {
		if n, err := s.Purge(ctx, time.Now().Add(-ttl)); err != nil {
			log.Warn("очищення подій", "err", err)
		} else if n > 0 {
			log.Info("видалено старі події", "count", n)
		}
		purgeSnapshots(snapshots, time.Now().Add(-ttl), log)
	}
	purge()
	tk := time.NewTicker(time.Hour)
	defer tk.Stop()
	for {
		select {
		case <-tk.C:
			purge()
		case <-ctx.Done():
			return
		}
	}
}

func purgeSnapshots(dir string, before time.Time, log *slog.Logger) {
	if dir == "" {
		return
	}
	files, _ := filepath.Glob(filepath.Join(dir, "[0-9]*.jpg"))
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil || !st.ModTime().Before(before) {
			continue
		}
		if err := os.Remove(f); err != nil {
			log.Warn("очищення знімків", "err", err)
		}
	}
}
