package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompleteThroughGuard(t *testing.T) {
	root, err := filepath.Abs("../../tmp")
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
	cfg := `{"planner":{"command":["/bin/sh","-c","echo '{\"outcome\":\"complete\",\"summary\":\"ready\",\"evidence\":\"checked\"}'"]},"worker":{"command":["/bin/sh","-c","exit 1"]},"guard":{"command":["/bin/sh","-c","echo '{\"outcome\":\"verified\",\"summary\":\"verified\",\"evidence\":\"inspected\"}'"]}}`
	if err = os.WriteFile(filepath.Join(dir, "agent-goal.json"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	if err = run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	if err = run([]string{"run", "test", "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	s, err := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "complete" || len(s.Journal) != 2 {
		t.Fatalf("unexpected state: %+v", s)
	}
}

func TestWorkerFailureRequiresReconciliationAcrossGoals(t *testing.T) {
	root, _ := filepath.Abs("../../tmp")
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
		if err := run([]string{"register", id, goal, "--workspace", dir}); err != nil {
			t.Fatal(err)
		}
	}
	if err := run([]string{"run", "first", "--workspace", dir}); err == nil {
		t.Fatal("expected worker failure")
	}
	s, err := load(filepath.Join(dir, ".agent-goal", "first", "state.json"))
	if err != nil || !s.Reconcile {
		t.Fatalf("missing reconciliation: %+v %v", s, err)
	}
	if err := run([]string{"run", "second", "--workspace", dir}); err == nil {
		t.Fatal("other goal should be blocked")
	}
	if err := run([]string{"run", "first", "--workspace", dir}); err == nil {
		t.Fatal("reconciliation required")
	}
}
