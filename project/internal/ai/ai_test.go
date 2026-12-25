package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"lookout/internal/errs"
)

const goodSc = `{"id":"S1","name":"n","category":"crossing","status":"pending","reviewed_by":"","note":"",
 "frames":[{"dets":[{"class":"person","conf":0.9,"x":1,"y":1,"w":10,"h":20}]}],"expect":{"min_ids":0,"max_ids":1,"classes":[]}}`

func TestValidationRejectsBad(t *testing.T) {
	cases := map[string]string{
		"зайве поле":       strings.Replace(goodSc, `"id":"S1"`, `"id":"S1","oops":1`, 1),
		"від'ємна ширина":  strings.Replace(goodSc, `"w":10`, `"w":-10`, 1),
		"порожні кадри":    strings.Replace(goodSc, `"frames":[{"dets":[{"class":"person","conf":0.9,"x":1,"y":1,"w":10,"h":20}]}]`, `"frames":[]`, 1),
		"NaN поза invalid": strings.Replace(goodSc, `"x":1`, `"x":"NaN"`, 1),
		"conf > 1":         strings.Replace(goodSc, `"conf":0.9`, `"conf":1.5`, 1),
	}
	for name, js := range cases {
		if _, err := Parse([]byte(js)); !errors.Is(err, errs.ErrInvalidConfig) {
			t.Errorf("%s: має відхилятися, отримано %v", name, err)
		}
	}
	if _, err := Parse([]byte(goodSc)); err != nil {
		t.Fatal(err)
	}
	nan := strings.Replace(strings.Replace(goodSc, `"x":1`, `"x":"NaN"`, 1), `"crossing"`, `"invalid_input"`, 1)
	if _, err := Parse([]byte(nan)); err != nil {
		t.Fatalf("NaN дозволений у invalid_input: %v", err)
	}
}

func TestParseResponseFences(t *testing.T) {
	text := "Ось сценарії:\n```json\n[" + goodSc + ",{\"id\":\"BAD\"}]\n```\nГотово."
	ok, rej, err := ParseResponse(text)
	if err != nil || len(ok) != 1 || len(rej) != 1 {
		t.Fatalf("%v %d %d", err, len(ok), len(rej))
	}
	if _, _, err := ParseResponse("не json"); err == nil {
		t.Fatal("очікувалась помилка")
	}
}

func TestNoKey(t *testing.T) {
	if _, err := NewClient(func(string) string { return "" }); !errors.Is(err, errs.ErrInvalidConfig) {
		t.Fatal(err)
	}
	env := map[string]string{"ANTHROPIC_API_KEY": "k"}
	get := func(k string) string { return env[k] }
	if _, err := NewClient(get); !errors.Is(err, errs.ErrInvalidConfig) || !strings.Contains(err.Error(), "LOOKOUT_AI_MODEL") {
		t.Fatalf("без моделі: %v", err)
	}
	env["LOOKOUT_AI_MODEL"] = "test-model"
	if c, err := NewClient(get); err != nil || c.Model != "test-model" {
		t.Fatalf("з моделлю: %v %v", c, err)
	}
}

func TestGenerateWithFakeAPI(t *testing.T) {
	arr := "[" + strings.Repeat(goodSc+",", 5)
	arr = strings.TrimSuffix(arr, ",") + "]"
	arr = strings.ReplaceAll(arr, `"status":"pending","reviewed_by":""`, `"status":"accepted","reviewed_by":"ШІ"`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "k" || r.URL.Path != "/v1/messages" {
			http.Error(w, "bad", http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"content": []map[string]string{{"type": "text", "text": arr}}})
	}))
	defer srv.Close()
	c := &Client{APIKey: "k", Model: "m", BaseURL: srv.URL, HTTP: srv.Client()}
	ok, _, req, _, err := Generate(context.Background(), c, "текст вимоги", "REQ-TRK-04", 5)
	if err != nil || len(ok) != 5 {
		t.Fatalf("%v %d", err, len(ok))
	}
	for _, s := range ok {
		if s.Status != Pending || s.ReviewedBy != "" {
			t.Fatalf("ШІ не може сам приймати: %+v", s)
		}
	}
	if strings.Contains(string(req), `"k"`) && strings.Contains(string(req), "x-api-key") {
		t.Fatal("ключ у тілі запиту")
	}
	bad := &Client{APIKey: "wrong", BaseURL: srv.URL, HTTP: srv.Client()}
	if _, _, _, _, err := Generate(context.Background(), bad, "x", "REQ-TRK-04", 5); err == nil {
		t.Fatal("очікувалась помилка HTTP 401")
	}
}

func TestExtractRequirementAndLog(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "03.md"), []byte("# x\n### REQ-TRK-04 Життєвий цикл\n- опис\n\n### REQ-TRK-05 Інше\n- інше\n"), 0o644)
	txt, err := ExtractRequirement(dir, "REQ-TRK-04")
	if err != nil || !strings.Contains(txt, "Життєвий цикл") || strings.Contains(txt, "REQ-TRK-05") {
		t.Fatalf("%v %q", err, txt)
	}
	if _, err := ExtractRequirement(dir, "REQ-NOPE-99"); !errors.Is(err, errs.ErrInvalidConfig) {
		t.Fatal(err)
	}
	if _, err := ExtractRequirement(dir, "../etc"); !errors.Is(err, errs.ErrInvalidConfig) {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "AI_LOG.md")
	LogRun(log, "m", "REQ-TRK-04", 8, 1, "тест")
	LogRun(log, "m", "REQ-TRK-04", 7, 0, "ще")
	b, _ := os.ReadFile(log)
	if strings.Count(string(b), "| REQ-TRK-04 |") != 2 || strings.Count(string(b), "# AI_LOG") != 1 {
		t.Fatalf("%s", b)
	}
}

func TestRunAndCheck(t *testing.T) {
	s, _ := Parse([]byte(goodSc))
	tr, _ := s.NewTracker("sort")
	if err := s.Check(s.Run(tr)); err != nil {
		t.Fatal(err)
	}
	s.Expect.MinIDs = 1
	tr, _ = s.NewTracker("sort")
	if err := s.Check(s.Run(tr)); err == nil {
		t.Fatal("один кадр не підтверджує трек: очікувався збій перевірки")
	}
}
