package agentgoal

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gemyago/agent-kit/experimental/agent-goal/internal/acp"
)

func configPath(dir string) string {
	p := filepath.Join(dir, ".agent-goal")
	if err := os.MkdirAll(p, 0700); err != nil {
		panic(err)
	}
	return filepath.Join(p, "agent-goal.json")
}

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
	if err = os.WriteFile(configPath(dir), fakeConfig(t, dir, []byte(cfg)), 0600); err != nil {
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
	if len(s.Journal) > 0 && len(s.Journal[0].References) != 5 {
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
	if err := os.WriteFile(configPath(dir), fakeConfig(t, dir, []byte(cfg)), 0600); err != nil {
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
	if err := os.WriteFile(configPath(dir), fakeConfig(t, dir, []byte(cfg)), 0600); err != nil {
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

func TestPlannerRetryConsumesRoundLimit(t *testing.T) {
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "agent-goal-retry-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	goal := filepath.Join(dir, "goal.md")
	if err := os.WriteFile(goal, []byte("done"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := `{"planner":{"command":["/bin/sh","-c","if [ ! -f failed ]; then touch failed; exit 1; fi; echo '{\"outcome\":\"work\",\"summary\":\"task\",\"assignment\":{\"task\":\"edit\"}}'"]},"worker":{"command":["/bin/sh","-c","echo '{\"outcome\":\"reported\",\"summary\":\"done\"}'"]},"guard":{"command":["/bin/sh","-c","echo '{\"outcome\":\"verified\",\"summary\":\"checked\",\"evidence\":\"observed\"}'"]}}`
	if err := os.WriteFile(configPath(dir), fakeConfig(t, dir, []byte(cfg)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	args := []string{"run", "test", "--workspace", dir, "--rounds", "1"}
	if err := Run(args); err == nil {
		t.Fatal("expected planner failure")
	}
	if err := Run(args); err != nil {
		t.Fatal(err)
	}
	s, err := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "paused" || s.Phase != "planner" || s.Round != 2 || s.Attempt != 1 || len(s.Journal) != 4 || s.Reason != "round limit reached" {
		t.Fatalf("retry exceeded round limit: %+v", s)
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
		{"cancel-plain", "", "cancel-plain", true},
		{"cancel-permission", "", "cancel-permission", true},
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
 elif method=='session/new':
  n=globals().get('n',0)+1; r={'sessionId':str(n),'configOptions':[]}
 elif method=='session/prompt':
  if n==1:
   v={'outcome':'work','summary':'task','assignment':'edit','evidence':'','reason':'','artifacts':[]}
   print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(v)}}}}),flush=True); r={'stopReason':'end_turn'}
   print(json.dumps({'jsonrpc':'2.0','id':i,'result':r}),flush=True); continue
  if sys.argv[1].startswith('cancel-'):
   if sys.argv[1]=='cancel-permission':
    print(json.dumps({'jsonrpc':'2.0','id':99,'method':'session/request_permission','params':{}}),flush=True)
    reply=json.loads(sys.stdin.readline())
    if reply.get('result',{}).get('outcome',{}).get('outcome')!='cancelled': sys.exit(7)
   print(json.dumps({'jsonrpc':'2.0','id':i,'result':{'stopReason':'cancelled'}}),flush=True)
   continue
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':sys.argv[1]}}}}),flush=True)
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
			cfg := map[string]interface{}{"agent": map[string]interface{}{"acp": []string{"python3", path, tc.response}}, "planner": map[string]interface{}{}, "worker": map[string]interface{}{"model": tc.model}, "guard": map[string]interface{}{}}
			b, _ := json.Marshal(cfg)
			os.WriteFile(configPath(dir), b, 0600)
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
			if strings.HasPrefix(tc.name, "cancel-") {
				if s.Status != "paused" || s.Phase != "worker" || s.Round != 1 || s.Attempt != 3 || s.InFlight != nil || j.Outcome != "failed" || j.Round != 1 || j.Attempt != 2 || j.Role != "worker" {
					t.Fatalf("cancelled worker state: %+v", s)
				}
				for _, ref := range j.References {
					if _, err := os.Stat(ref); err != nil {
						t.Fatal(err)
					}
				}
				diag, err := os.ReadFile(j.References[len(j.References)-1])
				if err != nil {
					t.Fatal(err)
				}
				permission := tc.name == "cancel-permission"
				if strings.Contains(s.Reason, "permission request was declined") != permission || strings.Contains(string(diag), "permission request cancelled") != permission || !strings.Contains(string(raw), "cancelled") {
					t.Fatalf("reason=%q logs=%s diagnostics=%s", s.Reason, raw, diag)
				}
				if err := Run([]string{"run", "test", "--workspace", dir}); err == nil || !strings.Contains(err.Error(), "reconcil") {
					t.Fatalf("recovery required: %v", err)
				}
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
	command := []string{"python3", "-c", `import sys,time; print('raw-stderr',file=sys.stderr,flush=True); print('{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":1,"agentCapabilities":{}}}',flush=True); time.sleep(5)`}
	c := roleConfig{Timeout: 1}
	stream, err := os.Create(prefix + "stderr.log")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var conn *acp.Connection
	open := func() error {
		var err error
		conn, err = acp.Open(acp.Request{Command: command, Workspace: dir, Stderr: stream})
		return err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if conn != nil {
				conn.Close()
			}
		}()
		invokeAttemptShared(dir, c, []byte(`{"role":"worker"}`), prefix, &conn, open, nil, nil)
	}()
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

// fakeConfig wraps old shell fixtures in a minimal ACP transport, exercising the real runner.
func fakeConfig(t *testing.T, dir string, data []byte) []byte {
	t.Helper()
	path := filepath.Join(dir, "fake-acp.py")
	script := `import json,sys,subprocess
commands=json.loads(sys.argv[1]); n=0
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id')
 if method=='initialize': r={'protocolVersion':1,'agentCapabilities':{'sessionCapabilities':{'close':{}}}}
 elif method=='session/new':
  n+=1; r={'sessionId':str(n),'configOptions':[]}
 elif method=='session/prompt':
  text=m['params']['prompt'][0]['text']; role=json.loads(text[text.rfind('\n\n')+2:])['role']
  p=subprocess.run(commands[role],capture_output=True,text=True)
  if p.returncode: sys.exit(p.returncode)
  value=json.loads(p.stdout)
  for key in ('assignment','evidence','reason'): value.setdefault(key,'')
  if isinstance(value['assignment'],dict): value['assignment']=json.dumps(value['assignment'])
  value.setdefault('artifacts',[])
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(value)}}}}),flush=True)
  r={'stopReason':'end_turn'}
 elif method=='session/close': r={}
 else: continue
 print(json.dumps({'jsonrpc':'2.0','id':i,'result':r}),flush=True)
`
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Planner struct {
			Command []string `json:"command"`
		} `json:"planner"`
		Worker struct {
			Command []string `json:"command"`
		} `json:"worker"`
		Guard struct {
			Command []string `json:"command"`
		} `json:"guard"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	commands, _ := json.Marshal(map[string][]string{"planner": fixture.Planner.Command, "worker": fixture.Worker.Command, "guard": fixture.Guard.Command})
	c := map[string]interface{}{"agent": map[string]interface{}{"acp": []string{"python3", path, string(commands)}}, "planner": map[string]interface{}{}, "worker": map[string]interface{}{}, "guard": map[string]interface{}{}}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDecodeResultRejectsInvalidSchema(t *testing.T) {
	for _, data := range []string{`bad`, `{}`, `{"outcome":"reported","summary":"ok","assignment":{},"evidence":"","reason":"","artifacts":[]}`, `{"outcome":"reported","summary":"ok","assignment":"","evidence":"","reason":"","artifacts":[],"extra":1}`} {
		var result roleResult
		if decodeResult([]byte(data), &result) == nil {
			t.Errorf("accepted %s", data)
		}
	}
}

func TestInterruptedWorkerRequiresReconciliation(t *testing.T) {
	base, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(base, "interrupted-worker-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	goal := filepath.Join(dir, "goal.md")
	if err := os.WriteFile(goal, []byte("goal"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".agent-goal", "test", "state.json")
	s, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	s.InFlight = &inFlight{Role: "worker", Round: 1, Attempt: 1, PrePrompt: false}
	if err := save(path, s); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"run", "test", "--workspace", dir}); err == nil || !strings.Contains(err.Error(), "reconcil") {
		t.Fatalf("expected reconciliation: %v", err)
	}
}

func TestRemovedAdapterRejected(t *testing.T) {
	base, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(base, "removed-adapter-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	goal := filepath.Join(dir, "goal.md")
	if err := os.WriteFile(goal, []byte("goal"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := `{"planner":{"adapter":"codex","command":["/bin/true"]},"worker":{"command":["/bin/true"]},"guard":{"command":["/bin/true"]}}`
	if err := os.WriteFile(configPath(dir), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"run", "test", "--workspace", dir}); err == nil || !strings.Contains(err.Error(), "adapter") {
		t.Fatalf("expected adapter rejection: %v", err)
	}
}

func TestSharedLauncherTwoRoles(t *testing.T) {
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "shared-runner-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	script := `import json,sys
n=0
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id')
 if method=='initialize': r={'protocolVersion':1,'agentCapabilities':{}}
 elif method=='session/new':
  n+=1; r={'sessionId':str(n),'configOptions':[]}
 elif method=='session/prompt':
  v={'outcome':'complete' if n==1 else 'verified','summary':'ok','assignment':'','evidence':'checked','reason':'','artifacts':['goal.md'] if n==1 else []}
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(v)}}}}),flush=True); r={'stopReason':'end_turn'}
 else: continue
 print(json.dumps({'jsonrpc':'2.0','id':i,'result':r}),flush=True)
`
	path := filepath.Join(dir, "fake.py")
	if err = os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	goal := filepath.Join(dir, "goal.md")
	if err = os.WriteFile(goal, []byte("goal"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, _ := json.Marshal(map[string]interface{}{"agent": map[string]interface{}{"acp": []string{"python3", path}}, "planner": map[string]interface{}{}, "worker": map[string]interface{}{}, "guard": map[string]interface{}{}})
	if err = os.WriteFile(configPath(dir), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	if err = Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	if err = Run([]string{"run", "test", "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	state, err := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
	if err != nil || state.Status != "complete" || len(state.Journal) != 2 {
		t.Fatalf("state=%+v err=%v", state, err)
	}
}

func TestInterruptedWorkerPersistsReconciliationWithoutReplay(t *testing.T) {
	base, e := filepath.Abs("../../../../tmp")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.MkdirAll(base, 0700); e != nil {
		t.Fatal(e)
	}
	dir, e := os.MkdirTemp(base, "interrupted-worker-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	script := `import json,sys,os
n=0
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id')
 if method=='initialize': r={'protocolVersion':1,'agentCapabilities':{'sessionCapabilities':{'close':{}}}}
 elif method=='session/new':
  n+=1; r={'sessionId':str(n)}
 elif method=='session/close': r={}
 elif method=='session/prompt':
  if n==2:
   open('worker-prompt','a').write('prompt\n')
   continue
  v={'outcome':'work','summary':'task','assignment':'edit','evidence':'','reason':'','artifacts':[]}
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(v)}}}}),flush=True); r={'stopReason':'end_turn'}
 else: continue
 print(json.dumps({'jsonrpc':'2.0','id':i,'result':r}),flush=True)
`
	path := filepath.Join(dir, "fake.py")
	if e = os.WriteFile(path, []byte(script), 0600); e != nil {
		t.Fatal(e)
	}
	goal := filepath.Join(dir, "goal.md")
	if e = os.WriteFile(goal, []byte("goal"), 0600); e != nil {
		t.Fatal(e)
	}
	cfg, _ := json.Marshal(map[string]interface{}{"agent": map[string]interface{}{"acp": []string{"python3", path}}, "planner": map[string]interface{}{}, "worker": map[string]interface{}{}, "guard": map[string]interface{}{}})
	if e = os.WriteFile(configPath(dir), cfg, 0600); e != nil {
		t.Fatal(e)
	}
	if e = Run([]string{"register", "test", goal, "--workspace", dir}); e != nil {
		t.Fatal(e)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(exe, "-test.run=^TestRunnerProcess$")
	cmd.Env = append(os.Environ(), "AG_TEST_WORKSPACE="+dir)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	marker := filepath.Join(dir, "worker-prompt")
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, e = os.Stat(marker); e == nil {
			break
		}
		if time.Now().After(deadline) {
			cmd.Process.Kill()
			cmd.Wait()
			t.Fatal("worker prompt not seen")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e = cmd.Process.Signal(syscall.SIGTERM); e != nil {
		t.Fatal(e)
	}
	_ = cmd.Wait()
	state, e := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
	if e != nil || !state.Reconcile {
		t.Fatalf("state=%+v err=%v", state, e)
	}
	if e = Run([]string{"run", "test", "--workspace", dir}); e == nil || !strings.Contains(e.Error(), "reconcil") {
		t.Fatalf("resume %v", e)
	}
	data, e := os.ReadFile(marker)
	if e != nil || string(data) != "prompt\n" {
		t.Fatalf("replayed %q: %v", data, e)
	}
}

func TestSessionLimitPausesRunAndResumeUsesFreshLauncher(t *testing.T) {
	root, err := filepath.Abs("../../../../tmp")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "runner-session-limit-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	script := `import json,sys
with open('launches','a') as f: f.write('launch\n')
n=0
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id')
 if method=='initialize': r={'protocolVersion':1,'agentCapabilities':{}}
 elif method=='session/new':
  n+=1; r={'sessionId':str(n)}
 elif method=='session/prompt':
  text=m['params']['prompt'][0]['text']; role=json.loads(text[text.rfind('\n\n')+2:])['role']
  with open('prompts','a') as f: f.write(role+'\n')
  outcome={'planner':'work','worker':'reported','guard':'blocked'}[role]
  v={'outcome':outcome,'summary':'ok','assignment':'edit','evidence':'checked','reason':'stop','artifacts':[]}
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(v)}}}}),flush=True); r={'stopReason':'end_turn'}
 else: continue
 print(json.dumps({'jsonrpc':'2.0','id':i,'result':r}),flush=True)
`
	path := filepath.Join(dir, "fake.py")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	goal := filepath.Join(dir, "goal.md")
	if err := os.WriteFile(goal, []byte("goal"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := json.Marshal(map[string]interface{}{"agent": map[string]interface{}{"acp": []string{"python3", path}}, "planner": map[string]interface{}{}, "worker": map[string]interface{}{}, "guard": map[string]interface{}{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath(dir), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"run", "test", "--workspace", dir}); err == nil || !strings.Contains(err.Error(), "session limit reached") {
		t.Fatalf("expected session limit: %v", err)
	}
	state, err := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
	if err != nil || state.Status != "paused" || state.Phase != "guard-assignment" || state.Reconcile || state.InFlight != nil {
		t.Fatalf("state=%+v err=%v", state, err)
	}
	assertFile := func(name, want string) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s=%q err=%v", name, got, err)
		}
	}
	assertFile("launches", "launch\n")
	assertFile("prompts", "planner\nworker\n")
	if err := Run([]string{"run", "test", "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	assertFile("launches", "launch\nlaunch\n")
	assertFile("prompts", "planner\nworker\nguard\n")
}
