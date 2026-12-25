package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"lookout/internal/ai"
)

func GenTests(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gen-tests", flag.ContinueOnError)
	fs.SetOutput(stdout)
	fs.Usage = func() {
		fmt.Fprint(stdout, "lookout gen-tests --target track --req REQ-TRK-04 --out testdata/ai/\n"+
			"lookout gen-tests --list-pending\nlookout gen-tests --accept SCN-01|all --by \"ПІБ рев'юера\" [--note текст]\n"+
			"lookout gen-tests --reject SCN-02 --by \"ПІБ\" --note причина\nlookout gen-tests --explain SCN-03\n\n"+
			"Генерація потребує ANTHROPIC_API_KEY і LOOKOUT_AI_MODEL. ШІ створює лише pending-сценарії; accepted ставить людина.\n\nПрапорці:\n")
		fs.PrintDefaults()
	}
	target := fs.String("target", "track", "що тестуємо (поки лише track)")
	req := fs.String("req", "REQ-TRK-04", "вимога, для якої генеруються сценарії")
	out := fs.String("out", "testdata/ai", "тека сценаріїв")
	specDir := fs.String("spec", filepath.Join("Rules", "requirements"), "тека специфікацій")
	n := fs.Int("n", 8, "кількість сценаріїв (5–10)")
	logPath := fs.String("log", "AI_LOG.md", "журнал використання ШІ")
	list := fs.Bool("list-pending", false, "показати сценарії, що очікують перегляду")
	accept := fs.String("accept", "", "ID сценарію (або all), який приймає людина")
	reject := fs.String("reject", "", "ID сценарію, який відхиляє людина")
	by := fs.String("by", "", "хто переглянув (обов'язково для --accept/--reject)")
	note := fs.String("note", "", "примітка рев'юера")
	explain := fs.String("explain", "", "ID сценарію: попросити ШІ пояснити падіння")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(stderr, "помилка:", err); return 1 }

	switch {
	case *list:
		scs, err := ai.Load(*out)
		if err != nil {
			return fail(err)
		}
		cnt := 0
		for _, s := range scs {
			if s.Status == ai.Pending {
				cnt++
				fmt.Fprintf(stdout, "%-8s %-20s %s\n", s.ID, s.Category, s.Name)
			}
		}
		fmt.Fprintf(stdout, "очікують перегляду: %d\n", cnt)
		return 0
	case *accept != "" || *reject != "":
		if *by == "" {
			return fail(fmt.Errorf("--by обов'язковий: рішення приймає людина"))
		}
		scs, err := ai.Load(*out)
		if err != nil {
			return fail(err)
		}
		status, id := ai.Accepted, *accept
		if *reject != "" {
			status, id = ai.Rejected, *reject
		}
		done := 0
		for _, s := range scs {
			if (id == "all" && s.Status == ai.Pending && status == ai.Accepted) || s.ID == id {
				s.Status, s.ReviewedBy = status, *by
				if *note != "" {
					s.Note = *note
				}
				if err := ai.Save(*out, s); err != nil {
					return fail(err)
				}
				done++
			}
		}
		if done == 0 {
			return fail(fmt.Errorf("сценарій %q не знайдено в %s", id, *out))
		}
		fmt.Fprintf(stdout, "оновлено сценаріїв: %d (%s). Не забудьте відобразити рішення в AI_LOG.md\n", done, status)
		return 0
	}

	if *target != "track" {
		return fail(fmt.Errorf("--target %q не підтримується (лише track)", *target))
	}
	client, err := ai.NewClient(os.Getenv)
	if err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if *explain != "" {
		scs, err := ai.Load(*out)
		if err != nil {
			return fail(err)
		}
		for _, s := range scs {
			if s.ID != *explain {
				continue
			}
			tr, err := s.NewTracker("sort")
			if err != nil {
				return fail(err)
			}
			got := s.Run(tr)
			mismatch := s.Check(got)
			if mismatch == nil {
				fmt.Fprintln(stdout, "сценарій проходить, пояснення не потрібне")
				return 0
			}
			text, err := ai.Explain(ctx, client, s, got, mismatch)
			if err != nil {
				return fail(err)
			}
			dir := filepath.Join(*out, "_explain")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fail(err)
			}
			if err := os.WriteFile(filepath.Join(dir, s.ID+".md"), []byte(text), 0o644); err != nil {
				return fail(err)
			}
			fmt.Fprintf(stdout, "збій: %v\nпояснення ШІ збережено в %s (лише підказка, статус не змінено)\n", mismatch, filepath.Join(dir, s.ID+".md"))
			return 0
		}
		return fail(fmt.Errorf("сценарій %q не знайдено", *explain))
	}

	reqText, err := ai.ExtractRequirement(*specDir, *req)
	if err != nil {
		return fail(err)
	}
	ok, rejected, reqBody, respBody, err := ai.Generate(ctx, client, reqText, *req, *n)
	raw := filepath.Join(*out, "_raw")
	stamp := time.Now().Format("20060102-150405")
	if werr := errors.Join(os.MkdirAll(raw, 0o755),
		os.WriteFile(filepath.Join(raw, stamp+"-request.json"), reqBody, 0o644),
		os.WriteFile(filepath.Join(raw, stamp+"-response.json"), respBody, 0o644)); werr != nil {
		fmt.Fprintln(stderr, "попередження: запит і відповідь не збережено:", werr)
	}
	if err != nil {
		return fail(err)
	}
	for _, s := range ok {
		if err := ai.Save(*out, s); err != nil {
			return fail(err)
		}
	}
	for _, e := range rejected {
		fmt.Fprintln(stderr, "відхилено валідацією:", e)
	}
	if err := ai.LogRun(*logPath, client.Model, *req, len(ok), len(rejected), "gen-tests; усі сценарії pending до людського перегляду"); err != nil {
		return fail(err)
	}
	fmt.Fprintf(stdout, "збережено сценаріїв: %d (pending), відхилено валідацією: %d. Далі: lookout gen-tests --list-pending\n", len(ok), len(rejected))
	return 0
}
