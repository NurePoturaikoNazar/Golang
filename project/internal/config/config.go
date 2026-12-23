package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"lookout/internal/errs"
)

type Key struct{ Name, Default, Usage string }

var Keys = []Key{
	{"listen", "127.0.0.1:8080", "адреса HTTP-сервера"},
	{"sources", "synthetic", "джерела через кому: synthetic, cam:0, шлях до файлу, rtsp://…"},
	{"model", "", "шлях до ONNX-моделі YOLO (потрібна збірка з тегом gocv)"},
	{"device", "cpu", "пристрій інференсу: cpu, opencl (GPU через OpenCL) або opencl16 (GPU, FP16)"},
	{"imgsz", "640", "розмір входу моделі (кратний 32; має збігатися з експортом: 320 швидше, 640 точніше)"},
	{"classes", "", "класи через кому (person,car); порожньо — усі"},
	{"conf", "0.25", "поріг confidence"},
	{"nms", "0.45", "поріг NMS"},
	{"workers", "0", "воркерів детекції на джерело (0 = NumCPU/2)"},
	{"queue", "2", "місткість черги кадрів (drop-oldest)"},
	{"max-age", "30", "кадрів життя треку без асоціації"},
	{"min-hits", "3", "асоціацій для підтвердження треку"},
	{"iou", "0.3", "мінімальний IoU асоціації"},
	{"tracker", "bytetrack", "алгоритм трекінгу: sort або bytetrack (bytetrack краще тримає треки при мерехтінні детекцій)"},
	{"db", "lookout.db", "файл SQLite; порожньо — без постійного сховища"},
	{"zones", "zones.json", "файл правил (лінії та зони)"},
	{"hysteresis", "15", "мертва зона навколо лінії в пікселях: дрібне тремтіння не дає подій line_cross"},
	{"heatmap", "16", "розмір сітки heatmap"},
	{"retention-days", "0", "видаляти події старші за N днів (0 = не видаляти)"},
	{"behavior", "on", "аналіз поведінки: жести, падіння, швидкість, ліміт людей у зоні (on|off)"},
	{"speed-limit", "0", "поріг швидкості в px/с для події speed_exceeded (0 = вимкнено)"},
	{"privacy", "off", "пікселізувати голови людей у відео і на знімках (on|off)"},
	{"snapshots", "", "папка для JPEG-знімків подій; порожньо — знімки вимкнено"},
	{"alarm-on", "zone_enter,dwell_exceeded,sos,fall,zone_crowded", "типи подій, що вмикають тривогу (перелік типів у docs/api.md)"},
	{"webhook", "", "адреса, куди надсилати тривоги (POST JSON); краще LOOKOUT_WEBHOOK"},
	{"log-level", "info", "debug|info|warn|error"},
	{"log-format", "text", "text|json"},
	{"token", "", "Bearer-токен (обов'язковий для не-локальної адреси); краще LOOKOUT_TOKEN"},
	{"demo-panic-on-frame", "-1", "демо: MockDetector панікує на цьому кадрі (-1 вимкнено)"},
}

type Config struct {
	vals, src map[string]string

	Print bool
	File  string
}

func envName(k string) string { return "LOOKOUT_" + strings.ToUpper(strings.ReplaceAll(k, "-", "_")) }

func bad(format string, a ...any) error {
	return fmt.Errorf(format+": %w", append(a, errs.ErrInvalidConfig)...)
}

func Load(args []string, getenv func(string) string, readFile func(string) ([]byte, error)) (*Config, error) {
	fl := flag.NewFlagSet("run", flag.ContinueOnError)
	fl.SetOutput(io.Discard)
	cfgPath := fl.String("config", "", "файл конфігурації (за замовчуванням lookout.yaml, якщо існує)")
	print := fl.Bool("print-config", false, "показати ефективну конфігурацію і вийти")
	flags := map[string]*string{}
	for _, k := range Keys {
		flags[k.Name] = fl.String(k.Name, "", k.Usage)
	}
	if err := fl.Parse(args); err != nil {
		return nil, bad("прапорці: %v", err)
	}
	set := map[string]bool{}
	fl.Visit(func(f *flag.Flag) { set[f.Name] = true })

	c := &Config{vals: map[string]string{}, src: map[string]string{}, Print: *print}
	path, explicit := *cfgPath, *cfgPath != ""
	if !explicit {
		if p := getenv("LOOKOUT_CONFIG"); p != "" {
			path, explicit = p, true
		} else {
			path = "lookout.yaml"
		}
	}
	file := map[string]any{}
	data, err := readFile(path)
	switch {
	case err == nil:
		c.File = path
		if err := yaml.Unmarshal(data, &file); err != nil {
			return nil, bad("%s: %v", path, err)
		}
	case explicit || !errors.Is(err, fs.ErrNotExist):
		return nil, bad("файл конфігурації %q: %v", path, err)
	}
	known := map[string]bool{}
	for _, k := range Keys {
		known[k.Name] = true
	}
	for name := range file {
		if !known[name] {
			return nil, bad("%s: невідомий ключ %q", path, name)
		}
	}
	for _, k := range Keys {
		switch v, inFile := file[k.Name]; {
		case set[k.Name]:
			c.vals[k.Name], c.src[k.Name] = *flags[k.Name], "прапорець"
		case getenv(envName(k.Name)) != "":
			c.vals[k.Name], c.src[k.Name] = getenv(envName(k.Name)), "env "+envName(k.Name)
		case inFile:
			c.vals[k.Name], c.src[k.Name] = fileValue(v), "файл "+path
		default:
			c.vals[k.Name], c.src[k.Name] = k.Default, "за замовчуванням"
		}
	}
	return c, c.validate()
}

func fileValue(v any) string {
	if l, ok := v.([]any); ok {
		parts := make([]string, len(l))
		for i, x := range l {
			parts[i] = fmt.Sprint(x)
		}
		return strings.Join(parts, ",")
	}
	if b, ok := v.(bool); ok {
		if b {
			return "on"
		}
		return "off"
	}
	return fmt.Sprint(v)
}

func LoadOS(args []string) (*Config, error) { return Load(args, os.Getenv, os.ReadFile) }

func (c *Config) Source(k string) string { return c.src[k] }

func (c *Config) Str(k string) string { return c.vals[k] }

func (c *Config) Int(k string) int { n, _ := strconv.Atoi(c.vals[k]); return n }

func (c *Config) Float(k string) float64 { f, _ := strconv.ParseFloat(c.vals[k], 64); return f }

func (c *Config) List(k string) []string {
	var out []string
	for _, p := range strings.Split(c.vals[k], ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (c *Config) validate() error {
	for _, k := range []string{"workers", "queue", "max-age", "min-hits", "heatmap", "retention-days", "demo-panic-on-frame", "imgsz"} {
		if _, err := strconv.Atoi(c.vals[k]); err != nil {
			return bad("%s=%q має бути цілим числом (джерело: %s)", k, c.vals[k], c.src[k])
		}
	}
	for _, k := range []string{"conf", "nms", "iou"} {
		f, err := strconv.ParseFloat(c.vals[k], 64)
		if err != nil || f < 0 || f > 1 {
			return bad("%s=%q має бути числом від 0 до 1 (джерело: %s)", k, c.vals[k], c.src[k])
		}
	}
	if h, err := strconv.ParseFloat(c.vals["hysteresis"], 64); err != nil || h < 0 {
		return bad("hysteresis=%q має бути числом ≥ 0 (джерело: %s)", c.vals["hysteresis"], c.src["hysteresis"])
	}
	if v, err := strconv.ParseFloat(c.vals["speed-limit"], 64); err != nil || !(v >= 0) {
		return bad("speed-limit=%q має бути числом ≥ 0 (джерело: %s)", c.vals["speed-limit"], c.src["speed-limit"])
	}
	for _, k := range []string{"behavior", "privacy"} {
		if v := c.vals[k]; v != "on" && v != "off" {
			return bad("%s=%q: on або off (джерело: %s)", k, v, c.src[k])
		}
	}
	if c.Int("imgsz") < 32 || c.Int("imgsz")%32 != 0 {
		return bad("imgsz=%q має бути кратним 32 (джерело: %s)", c.vals["imgsz"], c.src["imgsz"])
	}
	if d := c.vals["device"]; d != "cpu" && d != "opencl" && d != "opencl16" {
		return bad("device=%q: cpu, opencl або opencl16 (джерело: %s)", d, c.src["device"])
	}
	if c.Int("queue") < 1 || c.Int("min-hits") < 1 || c.Int("max-age") < 0 {
		return bad("queue ≥ 1, min-hits ≥ 1, max-age ≥ 0")
	}
	switch c.vals["log-level"] {
	case "debug", "info", "warn", "error":
	default:
		return bad("log-level=%q: debug|info|warn|error", c.vals["log-level"])
	}
	if f := c.vals["log-format"]; f != "text" && f != "json" {
		return bad("log-format=%q: text|json", f)
	}
	if t := c.vals["tracker"]; t != "sort" && t != "bytetrack" {
		return bad("tracker=%q: sort|bytetrack", t)
	}
	return nil
}

func (c *Config) String() string {
	names := make([]string, 0, len(c.vals))
	for k := range c.vals {
		names = append(names, k)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, k := range names {
		v := c.vals[k]
		if (k == "token" || k == "webhook") && v != "" {
			v = "***"
		}
		fmt.Fprintf(&b, "%-20s = %-28s # %s\n", k, v, c.src[k])
	}
	return b.String()
}
