package agentgoal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	if len(s.Journal) > 0 && len(s.Journal[0].References) != 4 {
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

func TestBuiltInCodexInvocation(t *testing.T) {
	base, err := filepath.Abs("../../../../tmp")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(base, "codex-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	script := filepath.Join(root, "codex")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > args\nwhile [ $# -gt 0 ]; do if [ \"$1\" = --output-schema ]; then cp \"$2\" schema-copy; break; fi; shift; done\ncat > prompt\nprintf '{\"outcome\":\"verified\",\"summary\":\"ok\",\"evidence\":\"checked\"}'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, role := range []string{"planner", "worker", "guard"} {
		c := roleConfig{Adapter: "codex", Model: "gpt-6-luna", ReasoningEffort: "high", Command: []string{script}}
		out, _, _, err := invoke(root, c, []byte(`{"role":"`+role+`","instructions":"test"}`))
		if err != nil || !json.Valid(out) {
			t.Fatalf("%s: %s %v", role, out, err)
		}
		args, err := os.ReadFile(filepath.Join(root, "args"))
		if err != nil {
			t.Fatal(err)
		}
		sandbox := "read-only"
		if role == "worker" {
			sandbox = "workspace-write"
		}
		for _, want := range []string{"gpt-6-luna", "model_reasoning_effort=high", sandbox} {
			if !strings.Contains(string(args), want) {
				t.Fatalf("missing %s: %s", want, args)
			}
		}
		gotSchema, err := os.ReadFile(filepath.Join(root, "schema-copy"))
		if err != nil {
			t.Fatal(err)
		}
		wantSchema, err := outputSchema(role)
		if err != nil || string(gotSchema) != string(wantSchema) {
			t.Fatalf("schema: %s %v", gotSchema, err)
		}
		prompt, err := os.ReadFile(filepath.Join(root, "prompt"))
		if err != nil || !strings.Contains(string(prompt), `"instructions":"test"`) {
			t.Fatalf("prompt: %s %v", prompt, err)
		}
	}
}

func TestCodexFailureReportsConfigurationAndStderrPath(t *testing.T) {
	base, err := filepath.Abs("../../../../tmp")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(base, "codex-failure-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	bin := filepath.Join(dir, "codex")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho 'unsupported reasoning effort for this model' >&2\nexit 2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	goal := filepath.Join(dir, "goal.md")
	if err := os.WriteFile(goal, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := `{"planner":{"adapter":"codex","model":"test-model","reasoning_effort":"high"},"worker":{"command":["/bin/sh"]},"guard":{"command":["/bin/sh"]}}`
	if err := os.WriteFile(filepath.Join(dir, "agent-goal.json"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	err = Run([]string{"run", "test", "--workspace", dir})
	log := filepath.Join(dir, ".agent-goal", "test", "rounds", "0001", "01-planner-stderr.log")
	if err == nil {
		t.Fatal("expected failure")
	}
	for _, want := range []string{"test-model", "high", "exit status 2", log} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("missing %q in %v", want, err)
		}
	}
	b, err := os.ReadFile(log)
	if err != nil || !strings.Contains(string(b), "unsupported reasoning effort") {
		t.Fatalf("stderr: %s %v", b, err)
	}
	s, err := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
	if err != nil || s.Status != "paused" || s.Reconcile || len(s.Journal) != 1 {
		t.Fatalf("state: %+v %v", s, err)
	}
}

func TestOutputSchemaMatchesRoleValidation(t *testing.T) {
	for role, outcomes := range roleOutcomes {
		data, err := outputSchema(role)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]struct {
				Enum []string `json:"enum"`
				Type string   `json:"type"`
			} `json:"properties"`
			Required   []string `json:"required"`
			Additional bool     `json:"additionalProperties"`
		}
		if err := json.Unmarshal(data, &schema); err != nil {
			t.Fatal(err)
		}
		if strings.Join(schema.Properties["outcome"].Enum, ",") != strings.Join(outcomes, ",") || schema.Properties["summary"].Type != "string" || schema.Properties["evidence"].Type != "string" || schema.Additional || len(schema.Required) != 6 {
			t.Fatalf("%s: %s", role, data)
		}
	}
	if _, err := outputSchema("unknown"); err == nil {
		t.Fatal("expected unknown role error")
	}
}

func TestACPWorkerFailuresAndLogs(t *testing.T) {
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, model, response string
		reconcile             bool
	}{
		{"pre-prompt", "missing", "", false},
		{"ambiguous", "", "bad", true},
		{"success", "", `{"outcome":"reported","summary":"done","assignment":"","evidence":"","reason":"","artifacts":[]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := os.MkdirTemp(root, "acp-runner-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			script := `import json,sys
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id')
 if method=='initialize': r={'protocolVersion':1,'agentCapabilities':{}}
 elif method=='session/new': r={'sessionId':'s','configOptions':[]}
 elif method=='session/prompt':
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':'s','update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':sys.argv[1]}}}}),flush=True)
  r={'stopReason':'end_turn'}
 else: continue
 print(json.dumps({'jsonrpc':'2.0','id':i,'result':r}),flush=True)
`
			path := filepath.Join(dir, "fake.py")
			if err := os.WriteFile(path, []byte(script), 0600); err != nil {
				t.Fatal(err)
			}
			goal := filepath.Join(dir, "goal.md")
			os.WriteFile(goal, []byte("goal"), 0600)
			cfg := config{Planner: roleConfig{Command: []string{"/bin/sh", "-c", `echo '{"outcome":"work","summary":"task","assignment":"edit"}'`}}, Worker: roleConfig{Adapter: "acp", Command: []string{"python3", path, tc.response}, Model: tc.model}, Guard: roleConfig{Command: []string{"/bin/sh", "-c", "exit 1"}}}
			b, _ := json.Marshal(cfg)
			os.WriteFile(filepath.Join(dir, "agent-goal.json"), b, 0600)
			if err := Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
				t.Fatal(err)
			}
			_ = Run([]string{"run", "test", "--workspace", dir})
			s, err := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
			if err != nil {
				t.Fatal(err)
			}
			if s.Reconcile != tc.reconcile {
				t.Fatalf("reconcile=%v state=%+v", s.Reconcile, s)
			}
			if len(s.Journal) < 2 {
				t.Fatalf("journal: %+v", s.Journal)
			}
			j := s.Journal[1]
			raw, err := os.ReadFile(filepath.Join(dir, ".agent-goal", "test", "rounds", "0001", "02-worker-stdout.log"))
			if err != nil || !strings.Contains(string(raw), "jsonrpc") {
				t.Fatalf("raw: %s %v", raw, err)
			}
			if len(j.References) < 3 || !strings.HasSuffix(j.References[len(j.References)-1], "diagnostics.log") {
				t.Fatalf("references: %+v", j)
			}
			if tc.name == "success" {
				result, err := os.ReadFile(filepath.Join(dir, ".agent-goal", "test", "rounds", "0001", "02-worker-result.json"))
				if err != nil || string(result) != tc.response {
					t.Fatalf("result: %s %v", result, err)
				}
			}
		})
	}
}

func TestACPStreamsLogsBeforeExit(t *testing.T) {
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "acp-stream-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	prefix := filepath.Join(dir, "attempt-")
	c := roleConfig{Adapter: "acp", Command: []string{"python3", "-c", `import sys,time; print('raw-stderr',file=sys.stderr,flush=True); print('{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{}}}',flush=True); time.sleep(5)`}, Timeout: 1}
	done := make(chan struct{})
	go func() { defer close(done); invokeAttempt(dir, c, []byte(`{"role":"worker"}`), prefix, nil) }()
	deadline := time.Now().Add(800 * time.Millisecond)
	for time.Now().Before(deadline) {
		out, _ := os.ReadFile(prefix + "stdout.log")
		stderr, _ := os.ReadFile(prefix + "stderr.log")
		if strings.Contains(string(out), "protocolVersion") && string(stderr) == "raw-stderr\n" {
			<-done
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	<-done
	t.Fatal("raw logs were not visible while the agent was running")
}
