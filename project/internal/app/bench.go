package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"runtime"
	"runtime/metrics"
	"time"

	"lookout/internal/analytics"
	"lookout/internal/capture"
	"lookout/internal/detect"
	"lookout/internal/pipeline"
	"lookout/internal/store"
	"lookout/internal/track"
)

func cpuSeconds() float64 {
	s := []metrics.Sample{{Name: "/cpu/classes/user:cpu-seconds"}, {Name: "/cpu/classes/gc/total:cpu-seconds"}}
	metrics.Read(s)
	var t float64
	for _, v := range s {
		if v.Value.Kind() == metrics.KindFloat64 {
			t += v.Value.Float64()
		}
	}
	return t
}

func Bench(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	fs.SetOutput(stdout)
	fs.Usage = func() {
		fmt.Fprint(stdout, "lookout bench [--duration 10s] [--fps 30] [--workers N] [--delay 0s] [--eval]\n\n"+
			"Вимірює пайплайн із синтетичним джерелом і MockDetector (--delay імітує вартість YOLO).\n"+
			"--duration 30m — soak-тест: порівнює кількість горутин на початку й у кінці.\n"+
			"--eval — порівняння SORT і ByteTrack за MOTA, IDF1, ID-switch.\n\nПрапорці:\n")
		fs.PrintDefaults()
	}
	dur := fs.Duration("duration", 10*time.Second, "тривалість вимірювання")
	fps := fs.Float64("fps", 30, "FPS джерела")
	workers := fs.Int("workers", 0, "воркерів детекції (0 = NumCPU/2)")
	delay := fs.Duration("delay", 0, "штучна затримка детектора")
	eval := fs.Bool("eval", false, "порівняти трекери замість виміру пайплайну")
	frames := fs.Int("frames", 1500, "кадрів для --eval")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *eval {
		evalTrackers(stdout, *frames)
		return 0
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	mem := store.NewMemorySink(1000)
	m, err := pipeline.NewManager(context.Background(), pipeline.Config{Workers: *workers, Log: log, Sinks: []store.EventSink{mem},
		Rules: analytics.NewRuleSet(mustRules()),
		NewDetector: func() (detect.Detector, error) {
			return &detect.MockDetector{Delay: func(int64) time.Duration { return *delay }}, nil
		},
		NewTracker: func() track.Tracker { return track.MustNewTracker(track.DefaultConfig()) }})
	if err != nil {
		fmt.Fprintln(stderr, "помилка:", err)
		return 1
	}
	src, err := m.Add("bench", fmt.Sprintf("synthetic:fps=%g", *fps))
	if err != nil {
		fmt.Fprintln(stderr, "помилка:", err)
		return 1
	}
	warm := min(2*time.Second, *dur/5)
	time.Sleep(warm)
	g0, cpu0, t0 := runtime.NumGoroutine(), cpuSeconds(), time.Now()
	f0 := src.Stats().Detected
	time.Sleep(*dur - warm)
	st, g1 := src.Stats(), runtime.NumGoroutine()
	elapsed, cpu1 := time.Since(t0).Seconds(), cpuSeconds()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	m.Close()

	fmt.Fprintf(stdout, "Пристрій: %s/%s, %d логічних CPU, %s\n", runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.Version())
	fmt.Fprintf(stdout, "Параметри: fps=%g, workers=%d, delay=%v, тривалість=%v\n\n", *fps, max(*workers, max(1, runtime.NumCPU()/2)), *delay, *dur)
	fmt.Fprintf(stdout, "FPS детекції       %.1f\n", float64(st.Detected-f0)/elapsed)
	fmt.Fprintf(stdout, "Затримка p50/p95   %.2f / %.2f мс (кадр → результат)\n", st.LatencyP50Ms, st.LatencyP95Ms)
	fmt.Fprintf(stdout, "Відкинуто кадрів   %d з %d\n", st.DroppedFrames, st.Frames)
	fmt.Fprintf(stdout, "CPU                %.1f%% одного ядра\n", (cpu1-cpu0)/elapsed*100)
	fmt.Fprintf(stdout, "Пам'ять            heap %.1f МБ, отримано від ОС %.1f МБ\n", float64(ms.HeapAlloc)/1e6, float64(ms.Sys)/1e6)
	verdict := "OK"
	if d := g1 - g0; d > 5 || d < -5 {
		verdict = "ПОМИЛКА: ріст горутин"
	}
	fmt.Fprintf(stdout, "Горутини           %d → %d (різниця ≤ 5: %s)\n", g0, g1, verdict)
	return 0
}

func mustRules() *analytics.Rules {
	r, err := analytics.ParseRules([]byte(defaultZones))
	if err != nil {
		panic(err)
	}
	return r
}

func evalTrackers(out io.Writer, n int) {
	src, _ := capture.NewSynthetic("eval", fmt.Sprintf("fps=0,frames=%d", n))
	det := &detect.MockDetector{MissProb: 0.1, LowConfProb: 0.25, Jitter: 2.5, Seed: 1}
	var high, all []track.EvalFrame
	for {
		f, err := src.Next(context.Background())
		if err != nil {
			break
		}
		dets, _ := det.Detect(context.Background(), f)
		var gt []track.GTObject
		for i, t := range f.Truth {
			gt = append(gt, track.GTObject{ID: i + 1, Class: t.Class, Box: detect.Box{X: t.X, Y: t.Y, W: t.W, H: t.H}})
		}
		hf := track.EvalFrame{GT: gt}
		for _, d := range dets {
			if d.Conf >= 0.5 {
				hf.Dets = append(hf.Dets, d)
			}
		}
		high = append(high, hf)
		all = append(all, track.EvalFrame{Dets: dets, GT: gt})
	}
	cfg := track.DefaultConfig()
	fmt.Fprintf(out, "Датасет: синтетична сцена, %d кадрів, 3 об'єкти; шум: пропуск 10%%, низька впевненість 25%%, зсув ±2.5 px\n\n", n)
	fmt.Fprintf(out, "%-10s %8s %8s %10s %6s %6s %12s\n", "Трекер", "MOTA", "IDF1", "ID-switch", "FP", "FN", "кадрів/с")
	for _, c := range []struct {
		name   string
		frames []track.EvalFrame
		mk     func() track.Tracker
	}{
		{"SORT", high, func() track.Tracker { t, _ := track.NewSORT(cfg); return t }},
		{"ByteTrack", all, func() track.Tracker { t, _ := track.NewByteTrack(cfg); return t }},
	} {
		start := time.Now()
		m := track.Evaluate(c.mk(), c.frames)
		fmt.Fprintf(out, "%-10s %8.3f %8.3f %10d %6d %6d %12.0f\n", c.name, m.MOTA, m.IDF1, m.IDSwitches, m.FP, m.FN, float64(len(c.frames))/time.Since(start).Seconds())
	}
}
