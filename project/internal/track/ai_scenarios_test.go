package track_test

import (
	"os"
	"path/filepath"
	"testing"

	"lookout/internal/ai"
)

func runScenarios(t *testing.T, dir string) (ran int) {
	scs, err := ai.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	include := os.Getenv("LOOKOUT_AI_INCLUDE_PENDING") == "1"
	for _, s := range scs {
		if s.Status != ai.Accepted && (!include || s.Status != ai.Pending) {
			continue
		}
		for _, kind := range []string{"sort", "bytetrack"} {
			ran++
			t.Run(s.ID+"/"+kind+"/"+s.Name, func(t *testing.T) {
				tr, err := s.NewTracker(kind)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.Check(s.Run(tr)); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
	return ran
}

func TestAIScenarios(t *testing.T) {
	if runScenarios(t, filepath.Join("..", "..", "testdata", "ai")) == 0 {
		t.Log("немає accepted сценаріїв: перегляньте чергу `lookout gen-tests --list-pending` і прийміть --accept")
	}
}

func TestAIScenarioRunnerSelfCheck(t *testing.T) {
	dir := t.TempDir()
	good := `{"id":"T1","name":"одна людина","category":"empty_frames","status":"accepted","reviewed_by":"тест","note":"",
	"frames":[{"dets":[{"class":"person","conf":0.9,"x":10,"y":10,"w":50,"h":100}]},{"dets":[{"class":"person","conf":0.9,"x":10,"y":10,"w":50,"h":100}]},
	{"dets":[{"class":"person","conf":0.9,"x":10,"y":10,"w":50,"h":100}]},{"dets":[{"class":"person","conf":0.9,"x":10,"y":10,"w":50,"h":100}]}],
	"expect":{"min_ids":1,"max_ids":1,"classes":["person"]}}`
	pending := `{"id":"T2","name":"pending","category":"x","status":"pending","reviewed_by":"","note":"","frames":[{"dets":[]}],"expect":{"min_ids":9,"max_ids":9,"classes":[]}}`
	os.WriteFile(filepath.Join(dir, "a.json"), []byte(good), 0o644)
	os.WriteFile(filepath.Join(dir, "b.json"), []byte(pending), 0o644)
	if n := runScenarios(t, dir); n != 2 {
		t.Fatalf("запущено %d, очікувалось 2", n)
	}
}

func TestAIScenariosAreValidAndCoverCategories(t *testing.T) {
	scs, err := ai.Load(filepath.Join("..", "..", "testdata", "ai"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, s := range scs {
		seen[s.Category] = true
	}
	for _, c := range ai.Categories {
		if !seen[c] {
			t.Errorf("немає сценарію категорії %s", c)
		}
	}
}
