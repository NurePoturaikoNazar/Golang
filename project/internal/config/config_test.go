package config

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"lookout/internal/errs"
)

func load(t *testing.T, args []string, env map[string]string, file string) (*Config, error) {
	return Load(args, func(k string) string { return env[k] }, func(p string) ([]byte, error) {
		if file == "" {
			return nil, fs.ErrNotExist
		}
		return []byte(file), nil
	})
}

func TestPrecedence(t *testing.T) {
	file := "listen: 1.1.1.1:1\nworkers: 5\nconf: 0.6\n"
	env := map[string]string{"LOOKOUT_WORKERS": "7", "LOOKOUT_CONF": "0.7"}
	c, err := load(t, []string{"--conf", "0.9"}, env, file)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][2]string{
		"conf":    {"0.9", "прапорець"},
		"workers": {"7", "env LOOKOUT_WORKERS"},
		"listen":  {"1.1.1.1:1", "файл"},
		"nms":     {"0.45", "за замовчуванням"},
	}
	for k, want := range cases {
		if c.Str(k) != want[0] || !strings.HasPrefix(c.Source(k), want[1]) {
			t.Errorf("%s = %q (%s), очікувалось %v", k, c.Str(k), c.Source(k), want)
		}
	}
	if out := c.String(); !strings.Contains(out, "# прапорець") {
		t.Fatalf("print-config: %s", out)
	}
}

func TestInvalid(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		file string
	}{
		"не число":         {[]string{"--workers", "x"}, ""},
		"conf поза [0,1]":  {[]string{"--conf", "2"}, ""},
		"невідомий ключ":   {nil, "oops: 1"},
		"невалідний yaml":  {nil, ":\n\t- ["},
		"невідомий прапор": {[]string{"--nope"}, ""},
		"log-level":        {[]string{"--log-level", "loud"}, ""},
	} {
		if _, err := load(t, tc.args, nil, tc.file); !errors.Is(err, errs.ErrInvalidConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestExplicitMissingFile(t *testing.T) {
	_, err := Load([]string{"--config", "nope.yaml"}, func(string) string { return "" },
		func(string) ([]byte, error) { return nil, fs.ErrNotExist })
	if !errors.Is(err, errs.ErrInvalidConfig) {
		t.Fatal(err)
	}
}

func TestListAndMask(t *testing.T) {
	c, _ := load(t, []string{"--classes", "person, car", "--token", "x", "--webhook", "https://hook/key"}, nil, "")
	if l := c.List("classes"); len(l) != 2 || l[1] != "car" {
		t.Fatal(l)
	}
	if strings.Contains(c.String(), "= x ") || strings.Contains(c.String(), "hook/key") {
		t.Fatal("токен або webhook не замасковано")
	}
	c2, _ := load(t, nil, nil, "sources: [synthetic, cam:0]\n")
	if len(c2.List("sources")) != 2 {
		t.Fatal(c2.List("sources"))
	}
}

func TestOnOffKeys(t *testing.T) {
	c, err := load(t, nil, nil, "privacy: true\nbehavior: off\n")
	if err != nil || c.Str("privacy") != "on" || c.Str("behavior") != "off" {
		t.Fatal(c.Str("privacy"), c.Str("behavior"), err)
	}
	for _, a := range [][]string{{"--privacy", "yes"}, {"--behavior", ""}, {"--speed-limit", "-1"}, {"--speed-limit", "NaN"}} {
		if _, err := load(t, a, nil, ""); err == nil {
			t.Fatalf("%v: очікувалась помилка", a)
		}
	}
}

func TestInvalidNewKeys(t *testing.T) {
	for _, kv := range [][2]string{{"imgsz", "100"}, {"hysteresis", "-1"}, {"device", "cuda"}} {
		_, err := load(t, []string{"--" + kv[0], kv[1]}, nil, "")
		if !errors.Is(err, errs.ErrInvalidConfig) {
			t.Errorf("%s=%s: очікувалась ErrInvalidConfig, отримано %v", kv[0], kv[1], err)
		}
	}
}
