package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"lookout/internal/errs"
)

// ModelPlaceholder — заглушка: справжню модель задає змінна LOOKOUT_AI_MODEL.
const ModelPlaceholder = "MODEL_NAME"

type Client struct {
	APIKey  string
	Model   string
	BaseURL string
	HTTP    *http.Client
}

func NewClient(getenv func(string) string) (*Client, error) {
	key := getenv("ANTHROPIC_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("не задано змінну середовища ANTHROPIC_API_KEY: %w", errs.ErrInvalidConfig)
	}
	c := &Client{APIKey: key, Model: ModelPlaceholder, BaseURL: "https://api.anthropic.com", HTTP: &http.Client{Timeout: 3 * time.Minute}}
	if m := getenv("LOOKOUT_AI_MODEL"); m != "" {
		c.Model = m
	}
	if u := getenv("LOOKOUT_AI_URL"); u != "" {
		c.BaseURL = u
	}
	if c.Model == ModelPlaceholder {
		return nil, fmt.Errorf("не задано модель у змінній середовища LOOKOUT_AI_MODEL: %w", errs.ErrInvalidConfig)
	}
	return c, nil
}

func (c *Client) Complete(ctx context.Context, system, user string) (text string, reqBody, respBody []byte, err error) {
	reqBody, _ = json.Marshal(map[string]any{
		"model": c.Model, "max_tokens": 16000, "system": system,
		"messages": []map[string]string{{"role": "user", "content": user}},
	})
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.BaseURL, "/")+"/v1/messages", bytes.NewReader(reqBody))
	if err != nil {
		return "", reqBody, nil, err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", c.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", reqBody, nil, fmt.Errorf("запит до Anthropic API: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ = io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode != 200 {
		return "", reqBody, respBody, fmt.Errorf("помилка Anthropic API: HTTP %d: %s", resp.StatusCode, firstLine(string(respBody)))
	}
	var out struct {
		Content []struct{ Type, Text string } `json:"content"`
	}
	if err := json.Unmarshal(respBody, &out); err != nil {
		return "", reqBody, respBody, fmt.Errorf("відповідь API: %w", err)
	}
	for _, p := range out.Content {
		if p.Type == "text" {
			text += p.Text
		}
	}
	return text, reqBody, respBody, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

var reqRe = regexp.MustCompile(`^REQ-[A-Z]+-\d{2}$`)

func ExtractRequirement(dir, id string) (string, error) {
	if !reqRe.MatchString(id) {
		return "", fmt.Errorf("невірний ідентифікатор вимоги %q: %w", id, errs.ErrInvalidConfig)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		text := string(b)
		i := strings.Index(text, "### "+id)
		if i < 0 {
			continue
		}
		rest := text[i:]
		if j := strings.Index(rest[4:], "\n### "); j >= 0 {
			rest = rest[:j+4]
		}
		return strings.TrimSpace(rest), nil
	}
	return "", fmt.Errorf("вимогу %s не знайдено в %s: %w", id, dir, errs.ErrInvalidConfig)
}

const systemPrompt = `Ти допомагаєш тестувати трекер об'єктів (SORT/ByteTrack) на Go. Згенеруй тестові сценарії.
Поверни ЛИШЕ JSON-масив сценаріїв, без пояснень і без markdown. Схема сценарію:
{"id":"string","name":"string","category":"crossing|occlusion|fast_motion|empty_frames|same_point_classes|invalid_input",
 "status":"pending","reviewed_by":"","note":"",
 "config":{"max_age":int,"min_hits":int}  (необов'язково; типово 30 і 3),
 "frames":[{"dets":[{"class":"person|car","conf":0..1,"x":number,"y":number,"w":number>0,"h":number>0}]}],
 "expect":{"min_ids":int,"max_ids":int,"classes":["person"],"rejected":int (необов'язково)}}
Правила: кадрів 10–60 на сценарій, координати в межах 640×480; кадр може мати "dets":[].
"expect" описує кількість РІЗНИХ підтверджених (confirmed) ID за весь сценарій: трек підтверджується після min_hits послідовних збігів (IoU≥0.3, той самий клас) і не дає ID, поки не підтверджений.
Єдиний сценарій з NaN/від'ємними розмірами має категорію invalid_input: NaN запиши рядком "NaN"; "rejected" — кількість таких детекцій.
status завжди "pending" — рішення приймає людина.`

func Generate(ctx context.Context, c *Client, reqText, reqID string, n int) (ok []*Scenario, rejected []error, req, resp []byte, err error) {
	n = min(max(n, 5), 10)
	user := fmt.Sprintf("Вимога:\n%s\n\nСтруктури: Detection{Class string; Conf float64; Box{X,Y,W,H float64}}, Track{ID int64; Class; Box; State: tentative|confirmed|lost|removed}.\n"+
		"Сигнатура: Tracker.Update(dets []Detection, ts time.Time) []Track.\nЗгенеруй %d сценаріїв, що покривають: два об'єкти, що перетинаються; об'єкт, що зник за перешкодою і з'явився знову; швидкий рух; порожні кадри; об'єкти різних класів в одній точці; NaN у координатах.", reqText, n)
	text, req, resp, err := c.Complete(ctx, systemPrompt, user)
	if err != nil {
		return nil, nil, req, resp, err
	}
	ok, rejected, err = ParseResponse(text)
	if err != nil {
		return nil, nil, req, resp, err
	}
	if len(ok) > 10 {
		ok = ok[:10]
	}
	for i, s := range ok {
		s.ID = fmt.Sprintf("%s-AI-%02d", reqID, i+1)
		s.Req, s.Status, s.ReviewedBy = reqID, Pending, ""
	}
	return ok, rejected, req, resp, nil
}

func Explain(ctx context.Context, c *Client, s *Scenario, got Outcome, mismatch error) (string, error) {
	b, _ := json.Marshal(s)
	user := fmt.Sprintf("Сценарій тесту трекера впав.\nСценарій: %s\nОчікувано: %+v\nФактично: %+v\nПомилка: %v\nПоясни коротко (українською) найімовірнішу причину: дефект трекера чи хибне очікування в сценарії.",
		b, s.Expect, got, mismatch)
	text, _, _, err := c.Complete(ctx, "Ти досвідчений Go-розробник, що аналізує падіння тестів.", user)
	return text, err
}

func LogRun(path, model, req string, generated, rejected int, note string) error {
	_, statErr := os.Stat(path)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if statErr != nil {
		fmt.Fprint(f, "# AI_LOG\n\nЖурнал використання ШІ (RULES.md, розділ 8).\n\n| Дата | Інструмент/модель | REQ | Згенеровано | Прийнято | Відхилено | Примітки |\n|---|---|---|---|---|---|---|\n")
	}
	_, err = fmt.Fprintf(f, "| %s | %s | %s | %d | 0 (очікує перегляду) | %d (валідація) | %s |\n",
		time.Now().Format("2006-01-02"), model, req, generated, rejected, strings.ReplaceAll(note, "|", "/"))
	return err
}
