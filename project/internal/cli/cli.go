package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"text/tabwriter"
	"time"
)

const Version = "0.1.0"

const (
	exitErr   = 1
	exitUsage = 2
	exitDown  = 3
)

type userErr struct {
	msg  string
	code int
}

func (e *userErr) Error() string { return e.msg }

func failf(code int, format string, a ...any) error { return &userErr{fmt.Sprintf(format, a...), code} }

const usage = `lookout — детекція та трекінг об'єктів з відео на localhost.

Використання: lookout <команда> [прапорці]

Сервер і інструменти:
  run          запустити сервер і пайплайн        (lookout run --help)
  bench        виміряти продуктивність і якість трекерів
  gen-tests    згенерувати тестові сценарії ШІ та керувати їх переглядом

Клієнт (працює з уже запущеним сервером):
  source add|list|rm   керування джерелами
  zones show|set       перегляд і завантаження ліній та зон
  events               перегляд і експорт подій
  stats                статистика
  completion bash      скрипт автодоповнення
  version

Спільні прапорці клієнта: --server (LOOKOUT_SERVER, типово http://127.0.0.1:8080), --token (LOOKOUT_TOKEN), --debug.
Приклади:
  lookout source add synthetic --id cam1
  lookout events --since 1h --class person --format csv > events.csv
`

func Main(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stdout, usage)
		if len(args) == 0 {
			return exitUsage
		}
		return 0
	}
	cmd, rest := args[0], args[1:]
	c := &client{out: stdout, errw: stderr, getenv: getenv}
	var err error
	switch cmd {
	case "version":
		fmt.Fprintln(stdout, "lookout", Version)
	case "source":
		err = c.source(rest)
	case "zones":
		err = c.zones(rest)
	case "events":
		err = c.events(rest)
	case "stats":
		err = c.stats(rest)
	case "completion":
		err = c.completion(rest)
	default:
		fmt.Fprintf(stderr, "невідома команда %q. Спробуйте: lookout --help\n", cmd)
		return exitUsage
	}
	if err == nil {
		return 0
	}
	var ue *userErr
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if errors.As(err, &ue) {
		fmt.Fprintln(stderr, "помилка:", ue.msg)
		return ue.code
	}
	fmt.Fprintln(stderr, "помилка:", err)
	return exitErr
}

type client struct {
	out, errw io.Writer
	getenv    func(string) string
	server    string
	token     string
	debug     bool
	pos       []string
}

func (c *client) flags(name, help string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(c.out)
	fs.Usage = func() {
		fmt.Fprintf(c.out, "%s\n\nПрапорці:\n", help)
		fs.PrintDefaults()
	}
	srv := c.getenv("LOOKOUT_SERVER")
	if srv == "" {
		srv = "http://127.0.0.1:8080"
	}
	fs.StringVar(&c.server, "server", srv, "адреса сервера")
	fs.StringVar(&c.token, "token", c.getenv("LOOKOUT_TOKEN"), "Bearer-токен")
	fs.BoolVar(&c.debug, "debug", false, "докладні помилки")
	return fs
}

func (c *client) parse(fs *flag.FlagSet, args []string) error {

	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return err
			}
			return failf(exitUsage, "%v", err)
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	c.pos = pos
	return nil
}

func (c *client) do(method, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequest(method, strings.TrimRight(c.server, "/")+path, bytes.NewReader(body))
	if err != nil {
		return nil, failf(exitUsage, "некоректна адреса сервера %q", c.server)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		msg := fmt.Sprintf("сервер за адресою %s не відповідає. Запустіть `lookout run`.", c.server)
		if c.debug {
			msg += " (" + err.Error() + ")"
		}
		return nil, failf(exitDown, "%s", msg)
	}
	return resp, nil
}

func (c *client) call(method, path string, body []byte) ([]byte, error) {
	resp, err := c.do(method, path, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		var e struct{ Error, Code string }
		if json.Unmarshal(b, &e) == nil && e.Error != "" {
			return nil, failf(exitErr, "%s (%s)", e.Error, e.Code)
		}
		return nil, failf(exitErr, "сервер відповів HTTP %d", resp.StatusCode)
	}
	return b, nil
}

func (c *client) source(args []string) error {
	if len(args) == 0 {
		return failf(exitUsage, "використання: lookout source add <spec> [--id ID] | list | rm <id>")
	}
	sub, rest := args[0], args[1:]
	fs := c.flags("source "+sub, "lookout source add <spec> [--id ID]  — додати джерело (synthetic, cam:0, файл, rtsp://…)\nlookout source list\nlookout source rm <id>")
	id := fs.String("id", "", "ідентифікатор нового джерела")
	if err := c.parse(fs, rest); err != nil {
		return err
	}
	switch sub {
	case "add":
		if len(c.pos) != 1 {
			return failf(exitUsage, "використання: lookout source add <spec> [--id ID]")
		}
		body, _ := json.Marshal(map[string]string{"spec": c.pos[0], "id": *id})
		b, err := c.call("POST", "/api/sources", body)
		if err != nil {
			return err
		}
		var s srcInfo
		if err := json.Unmarshal(b, &s); err != nil {
			return failf(exitErr, "незрозуміла відповідь сервера: %v", err)
		}
		fmt.Fprintf(c.out, "додано джерело %s (%s)\n", s.SourceID, s.Spec)
	case "list":
		b, err := c.call("GET", "/api/sources", nil)
		if err != nil {
			return err
		}
		var l []srcInfo
		if err := json.Unmarshal(b, &l); err != nil {
			return failf(exitErr, "некоректна відповідь сервера")
		}
		tw := tabwriter.NewWriter(c.out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tСПЕЦИФІКАЦІЯ\tСТАТУС\tFPS\tТРЕКИ\tВІДКИНУТО\tПОМИЛКА")
		for _, s := range l {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%.1f\t%d\t%d\t%s\n", s.SourceID, s.Spec, s.Status, s.CaptureFPS, s.ActiveTracks, s.DroppedFrames, s.Error)
		}
		tw.Flush()
	case "rm":
		if len(c.pos) != 1 {
			return failf(exitUsage, "використання: lookout source rm <id>")
		}
		if _, err := c.call("DELETE", "/api/sources/"+url.PathEscape(c.pos[0]), nil); err != nil {
			return err
		}
		fmt.Fprintf(c.out, "джерело %s видалено\n", c.pos[0])
	default:
		return failf(exitUsage, "невідома підкоманда source %q (add|list|rm)", sub)
	}
	return nil
}

type srcInfo struct {
	SourceID      string  `json:"source_id"`
	Spec          string  `json:"spec"`
	Status        string  `json:"status"`
	Error         string  `json:"error"`
	CaptureFPS    float64 `json:"capture_fps"`
	ActiveTracks  int     `json:"active_tracks"`
	DroppedFrames int64   `json:"dropped_frames"`
}

func (c *client) zones(args []string) error {
	if len(args) == 0 {
		return failf(exitUsage, "використання: lookout zones show | set <файл>")
	}
	sub, rest := args[0], args[1:]
	fs := c.flags("zones "+sub, "lookout zones show\nlookout zones set <zones.json>")
	if err := c.parse(fs, rest); err != nil {
		return err
	}
	switch sub {
	case "show":
		b, err := c.call("GET", "/api/zones", nil)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		if err := json.Indent(&buf, b, "", "  "); err != nil {
			return failf(exitErr, "незрозуміла відповідь сервера: %v", err)
		}
		fmt.Fprintln(c.out, buf.String())
	case "set":
		if len(c.pos) != 1 {
			return failf(exitUsage, "використання: lookout zones set <файл>")
		}
		data, err := os.ReadFile(c.pos[0])
		if err != nil {
			return failf(exitErr, "не вдалося прочитати файл %q: %v", c.pos[0], errors.Unwrap(err))
		}
		if _, err := c.call("PUT", "/api/zones", data); err != nil {
			return err
		}
		fmt.Fprintln(c.out, "правила оновлено")
	default:
		return failf(exitUsage, "невідома підкоманда zones %q (show|set)", sub)
	}
	return nil
}

func (c *client) events(args []string) error {
	fs := c.flags("events", "lookout events [--since 1h] [--class person] [--type line_cross] [--source ID] [--limit N] [--format table|json|csv]")
	since := fs.String("since", "", "тривалість (1h) або час RFC3339")
	class := fs.String("class", "", "клас об'єкта")
	typ := fs.String("type", "", "тип події: line_cross, zone_enter, zone_exit, dwell_exceeded, hand_raised, sos, hand_at_face, fall, speed_exceeded, zone_crowded")
	srcID := fs.String("source", "", "ID джерела")
	limit := fs.Int("limit", 0, "кількість найновіших подій (0 = типово)")
	format := fs.String("format", "table", "table|json|csv")
	if err := c.parse(fs, args); err != nil {
		return err
	}
	q := url.Values{}
	for k, v := range map[string]string{"since": *since, "class": *class, "type": *typ, "source": *srcID} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if *limit > 0 {
		q.Set("limit", fmt.Sprint(*limit))
	}
	switch *format {
	case "json", "csv":
		q.Set("format", *format)
		resp, err := c.do("GET", "/api/events?"+q.Encode(), nil)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			b, _ := io.ReadAll(resp.Body)
			var e struct{ Error, Code string }
			if json.Unmarshal(b, &e) != nil || e.Error == "" {
				return failf(exitErr, "сервер відповів %s", resp.Status)
			}
			return failf(exitErr, "%s (%s)", e.Error, e.Code)
		}
		_, err = io.Copy(c.out, resp.Body)
		return err
	case "table":
		b, err := c.call("GET", "/api/events?"+q.Encode(), nil)
		if err != nil {
			return err
		}
		var evs []struct {
			ID        int64     `json:"id"`
			Type      string    `json:"type"`
			Time      time.Time `json:"time"`
			SourceID  string    `json:"source_id"`
			TrackID   int64     `json:"track_id"`
			Class     string    `json:"class"`
			RuleID    string    `json:"rule_id"`
			Direction string    `json:"direction"`
		}
		if err := json.Unmarshal(b, &evs); err != nil {
			return failf(exitErr, "некоректна відповідь сервера")
		}
		tw := tabwriter.NewWriter(c.out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ЧАС\tТИП\tДЖЕРЕЛО\tТРЕК\tКЛАС\tПРАВИЛО\tНАПРЯМОК")
		for _, e := range evs {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\t%s\t%s\n", e.Time.Local().Format("15:04:05"), e.Type, e.SourceID, e.TrackID, e.Class, e.RuleID, e.Direction)
		}
		return tw.Flush()
	}
	return failf(exitUsage, "--format: table, json або csv")
}

func (c *client) stats(args []string) error {
	fs := c.flags("stats", "lookout stats [--json]")
	asJSON := fs.Bool("json", false, "вивести JSON")
	if err := c.parse(fs, args); err != nil {
		return err
	}
	b, err := c.call("GET", "/api/stats", nil)
	if err != nil {
		return err
	}
	if *asJSON {
		fmt.Fprintln(c.out, string(b))
		return nil
	}
	var o struct {
		Total   stat   `json:"total"`
		Sources []stat `json:"sources"`
		Lost    int64  `json:"lost_events"`
		Sink    int64  `json:"sink_errors"`
		Gor     int    `json:"goroutines"`
	}
	if err := json.Unmarshal(b, &o); err != nil {
		return failf(exitErr, "некоректна відповідь сервера")
	}
	tw := tabwriter.NewWriter(c.out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ДЖЕРЕЛО\tСТАТУС\tFPS ЗАХОПЛ.\tFPS ДЕТЕКЦ.\tp50 мс\tp95 мс\tТРЕКИ\tВІДКИНУТО\tПАНІК\tПОДІЙ")
	for _, s := range append(o.Sources, o.Total) {
		fmt.Fprintf(tw, "%s\t%s\t%.1f\t%.1f\t%.1f\t%.1f\t%d\t%d\t%d\t%d\n", s.SourceID, s.Status, s.CaptureFPS, s.DetectFPS, s.P50, s.P95, s.Active, s.Dropped, s.Panics, s.Events)
	}
	tw.Flush()
	for _, l := range o.Total.Lines {
		fmt.Fprintf(c.out, "лінія %-10s %-8s in=%d out=%d\n", l.LineID, l.Class, l.In, l.Out)
	}
	for _, s := range o.Sources {
		for _, z := range s.Zones {
			limit := ""
			if z.Max > 0 {
				limit = fmt.Sprintf(" (ліміт %d)", z.Max)
			}
			fmt.Fprintf(c.out, "зона %-10s %-8s людей=%d%s\n", z.ZoneID, s.SourceID, z.People, limit)
		}
	}
	fmt.Fprintf(c.out, "втрачено подій: %d, помилок sink: %d, горутин: %d\n", o.Lost, o.Sink, o.Gor)
	return nil
}

type stat struct {
	SourceID   string  `json:"source_id"`
	Status     string  `json:"status"`
	CaptureFPS float64 `json:"capture_fps"`
	DetectFPS  float64 `json:"detect_fps"`
	P50        float64 `json:"latency_p50_ms"`
	P95        float64 `json:"latency_p95_ms"`
	Active     int     `json:"active_tracks"`
	Dropped    int64   `json:"dropped_frames"`
	Panics     int64   `json:"panics_recovered"`
	Events     int64   `json:"events"`
	Lines      []struct {
		LineID string `json:"line_id"`
		Class  string `json:"class"`
		In     int    `json:"in"`
		Out    int    `json:"out"`
	} `json:"lines"`
	Zones []struct {
		ZoneID string `json:"zone_id"`
		People int    `json:"people"`
		Max    int    `json:"max"`
	} `json:"zones"`
}

const bashCompletion = `_lookout() {
  local cur=${COMP_WORDS[COMP_CWORD]}
  if [ "$COMP_CWORD" -eq 1 ]; then
    COMPREPLY=( $(compgen -W "run bench gen-tests source zones events stats completion version help" -- "$cur") )
  elif [ "${COMP_WORDS[1]}" = "source" ] && [ "$COMP_CWORD" -eq 2 ]; then
    COMPREPLY=( $(compgen -W "add list rm" -- "$cur") )
  elif [ "${COMP_WORDS[1]}" = "zones" ] && [ "$COMP_CWORD" -eq 2 ]; then
    COMPREPLY=( $(compgen -W "show set" -- "$cur") )
  fi
}
complete -F _lookout lookout
`

func (c *client) completion(args []string) error {
	if len(args) != 1 || args[0] != "bash" {
		return failf(exitUsage, "використання: lookout completion bash")
	}
	fmt.Fprint(c.out, bashCompletion)
	return nil
}
