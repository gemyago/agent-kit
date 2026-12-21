package agentgoal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompleteThroughGuard(t *testing.T) {
	root, err := filepath.Abs("../../../../tmp")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "agent-goal-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	goal := filepath.Join(dir, "input.md")
	if err = os.WriteFile(goal, []byte("Done"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := `{"planner":{"command":["/bin/sh","-c","echo '{\"outcome\":\"complete\",\"summary\":\"ready\",\"evidence\":\"checked\",\"artifacts\":[\"input.md\"]}'"]},"worker":{"command":["/bin/sh","-c","exit 1"]},"guard":{"command":["/bin/sh","-c","echo '{\"outcome\":\"verified\",\"summary\":\"verified\",\"evidence\":\"inspected\"}'"]}}`
	if err = os.WriteFile(filepath.Join(dir, "agent-goal.json"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	if err = Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	if err = Run([]string{"run", "test", "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	s, err := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Journal) > 0 && len(s.Journal[0].References) != 3 {
		t.Fatalf("missing copied evidence reference: %+v", s.Journal[0])
	}
	if s.Status != "complete" || len(s.Journal) != 2 {
		t.Fatalf("unexpected state: %+v", s)
	}
}

func TestWorkerFailureRequiresReconciliationAcrossGoals(t *testing.T) {
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "agent-goal-recovery-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	goal := filepath.Join(dir, "goal.md")
	os.WriteFile(goal, []byte("test"), 0600)
	cfg := `{"planner":{"command":["/bin/sh","-c","echo '{\"outcome\":\"work\",\"summary\":\"task\",\"assignment\":{\"task\":\"edit\"}}'"]},"worker":{"command":["/bin/sh","-c","echo changed > changed; exit 1"]},"guard":{"command":["/bin/sh","-c","exit 1"]}}`
	if err := os.WriteFile(filepath.Join(dir, "agent-goal.json"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"first", "second"} {
		if err := Run([]string{"register", id, goal, "--workspace", dir}); err != nil {
			t.Fatal(err)
		}
	}
	if err := Run([]string{"run", "first", "--workspace", dir}); err == nil {
		t.Fatal("expected worker failure")
	}
	s, err := load(filepath.Join(dir, ".agent-goal", "first", "state.json"))
	if err != nil || !s.Reconcile {
		t.Fatalf("missing reconciliation: %+v %v", s, err)
	}
	if err := Run([]string{"run", "second", "--workspace", dir}); err == nil {
		t.Fatal("other goal should be blocked")
	}
	if err := Run([]string{"run", "first", "--workspace", dir}); err == nil {
		t.Fatal("reconciliation required")
	}
}

func TestArtifactValidation(t *testing.T) {
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "artifact-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	if _, missing, err := readArtifact(dir, "missing", true); err != nil || !missing {
		t.Fatalf("missing: %v %v", missing, err)
	}
	if _, _, err := readArtifact(dir, "../missing", true); err == nil {
		t.Fatal("outside missing path accepted")
	}
	if err := os.Symlink(root, filepath.Join(dir, "escape")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readArtifact(dir, "escape/missing", true); err == nil {
		t.Fatal("symlink escape accepted")
	}
	if err := os.WriteFile(filepath.Join(dir, "large"), make([]byte, (1<<20)+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readArtifact(dir, "large", false); err == nil {
		t.Fatal("large artifact accepted")
	}
	if _, _, err := readArtifact(dir, ".", false); err == nil {
		t.Fatal("directory accepted")
	}
}

func TestStructuredRoleResults(t *testing.T) {
	for _, raw := range []string{`{}`, `[]`, `" "`, `{"criterion":[]}`, `[null]`, `42`, `{"x":" "}`} {
		for _, role := range []string{"planner", "guard"} {
			r := roleResult{Outcome: "complete", Summary: "ready", Evidence: []byte(raw)}
			if role == "guard" {
				r.Outcome = "verified"
			}
			if validate(".", role, r) == nil {
				t.Errorf("%s accepted evidence %s", role, raw)
			}
		}
		if validate(".", "planner", roleResult{Outcome: "work", Summary: "task", Assignment: []byte(raw)}) == nil {
			t.Errorf("accepted assignment %s", raw)
		}
	}
	for _, raw := range []string{`"checked"`, `{"criterion":["observed"]}`} {
		if !meaningfulText([]byte(raw)) {
			t.Errorf("rejected %s", raw)
		}
	}
	if validate(".", "worker", roleResult{Outcome: "reported", Summary: " "}) == nil {
		t.Fatal("accepted blank report")
	}
}

func TestRoundLimitResume(t *testing.T) {
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "agent-goal-rounds-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	goal := filepath.Join(dir, "goal.md")
	if err := os.WriteFile(goal, []byte("done"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := `{"planner":{"command":["/bin/sh","-c","if [ -f planned ]; then echo '{\"outcome\":\"complete\",\"summary\":\"done\",\"evidence\":\"checked\"}'; else touch planned; echo '{\"outcome\":\"work\",\"summary\":\"task\",\"assignment\":{\"task\":\"edit\"}}'; fi"]},"worker":{"command":["/bin/sh","-c","echo '{\"outcome\":\"reported\",\"summary\":\"changed and checked\"}'"]},"guard":{"command":["/bin/sh","-c","echo '{\"outcome\":\"verified\",\"summary\":\"checked\",\"evidence\":\"observed\"}'"]}}`
	if err := os.WriteFile(filepath.Join(dir, "agent-goal.json"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(dir, ".agent-goal", "test", "state.json")
	if err := Run([]string{"run", "test", "--workspace", dir, "--rounds", "1"}); err != nil {
		t.Fatal(err)
	}
	s, err := load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "paused" || s.Phase != "planner" || len(s.Journal) != 3 {
		t.Fatalf("first run: %+v", s)
	}
	if err := Run([]string{"run", "test", "--workspace", dir, "--rounds", "1"}); err != nil {
		t.Fatal(err)
	}
	s, err = load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "complete" || len(s.Journal) != 5 {
		t.Fatalf("resume: %+v", s)
	}
}
