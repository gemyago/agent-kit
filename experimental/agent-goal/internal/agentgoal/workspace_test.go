package agentgoal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func workspaceTestDir(t *testing.T) string {
	t.Helper()
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "workspace-check-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func TestSetupWorkspace(t *testing.T) {
	dir := workspaceTestDir(t)
	if err := Run([]string{"setup", "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".agent-goal", "agent-goal.json")
	draft, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	role := map[string]any{"model": "", "reasoning_effort": "", "timeout_seconds": float64(900)}
	want := map[string]any{
		"agent":   map[string]any{"acp": []any{"codex-acp"}},
		"planner": role, "worker": role, "guard": role,
	}
	var got map[string]any
	if err := json.Unmarshal(draft, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected draft: %s (%v)", draft, err)
	}
	if err := os.WriteFile(path, []byte("custom"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agent-goal.json"), []byte("legacy"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"setup", "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if string(b) != "custom" {
		t.Fatalf("clobbered: %s", b)
	}
	stateDir := filepath.Join(dir, ".agent-goal", "existing")
	if err := os.MkdirAll(stateDir, 0700); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(stateDir, "state.json")
	if err := os.WriteFile(statePath, []byte("unchanged state"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := setupWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	if state, err := os.ReadFile(statePath); err != nil || string(state) != "unchanged state" {
		t.Fatalf("state changed: %s %v", state, err)
	}
	dir2 := workspaceTestDir(t)
	os.WriteFile(filepath.Join(dir2, "agent-goal.json"), []byte("legacy"), 0600)
	var wg sync.WaitGroup
	errs := make(chan error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- setupWorkspace(dir2) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	b, _ = os.ReadFile(filepath.Join(dir2, ".agent-goal", "agent-goal.json"))
	if !bytes.Equal(b, draft) {
		t.Fatalf("draft: %s", b)
	}
	b, _ = os.ReadFile(filepath.Join(dir2, "agent-goal.json"))
	if string(b) != "legacy" {
		t.Fatal("legacy changed")
	}
	if _, err := os.Stat(filepath.Join(dir2, ".agent-goal", ".gitignore")); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"setup", "goal", "--workspace", dir}); err == nil {
		t.Fatal("accepted goal ID")
	}
}

const checkFake = `import json,sys
n=0
scenario=sys.argv[1]
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id'); p=m.get('params',{})
 if method=='initialize':
  with open('starts','a') as f: f.write('start\n')
  r={'protocolVersion':1,'agentCapabilities':{} if scenario=='rollover' else {'sessionCapabilities':{'close':{}}}}
 elif method=='session/new':
  opts=[{'id':k,'category':k,'type':'select','currentValue':'default','options':[{'value':v} for v in vs]} for k,vs in [('model',['model1','model2','model3']),('thought_level',['high'])]]
  n+=1; r={'sessionId':str(n),'configOptions':opts}
 elif method=='session/set_config_option':
  for o in opts:
   if o['id']==p['configId']: o['currentValue']=p['value']
  r={'configOptions':opts}
 elif method=='session/prompt':
  with open('checks','a') as f: f.write(json.dumps({'session':n,'options':opts,'prompt':p})+'\n')
  reply={'reply':'bad' if scenario=='bad' else 'ok'}
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(reply)}}}}),flush=True); r={'stopReason':'end_turn'}
 elif method=='session/close': r={}
 else: continue
 print(json.dumps({'jsonrpc':'2.0','id':i,'result':r}),flush=True)
`

func TestCheckWorkspace(t *testing.T) {
	for _, scenario := range []string{"ok", "rollover", "bad", "launch", "unavailable-effort"} {
		t.Run(scenario, func(t *testing.T) {
			dir := workspaceTestDir(t)
			fake := filepath.Join(dir, "fake.py")
			if err := os.WriteFile(fake, []byte(checkFake), 0600); err != nil {
				t.Fatal(err)
			}
			command := []string{"python3", fake, scenario}
			if scenario == "launch" {
				command = []string{"python3", "-c", "raise SystemExit(1)"}
			}
			role := roleConfig{Model: "model1", ReasoningEffort: "high", Timeout: 3}
			cfg := config{Planner: role, Worker: role, Guard: role}
			cfg.Agent.ACP = command
			cfg.Worker.Model = "model2"
			cfg.Guard.Model = "model3"
			if scenario == "unavailable-effort" {
				cfg.Planner.ReasoningEffort = "unavailable"
			}
			b, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(configPath(dir), b, 0600); err != nil {
				t.Fatal(err)
			}
			err = Run([]string{"check", "--workspace", dir})
			passing := scenario == "ok" || scenario == "rollover"
			if passing && err != nil {
				t.Fatal(err)
			}
			if !passing && (err == nil || !strings.Contains(err.Error(), "planner")) {
				t.Fatalf("error: %v", err)
			}
			if scenario == "unavailable-effort" {
				if !strings.Contains(err.Error(), `check planner (session_configuration): ACP thought_level "unavailable" unavailable; choices: high`) {
					t.Fatalf("error: %v", err)
				}
				if _, err := os.Stat(filepath.Join(dir, "checks")); !os.IsNotExist(err) {
					t.Fatalf("unexpected prompt: %v", err)
				}
			}
			if passing {
				b, _ = os.ReadFile(filepath.Join(dir, "checks"))
				lines := strings.Split(strings.TrimSpace(string(b)), "\n")
				if len(lines) != 3 {
					t.Fatalf("checks: %s", b)
				}
				for index, line := range lines {
					if !strings.Contains(line, fmt.Sprintf(`"currentValue": "model%d"`, index+1)) || !strings.Contains(line, `"currentValue": "high"`) || !strings.Contains(line, "Do not use tools") {
						t.Fatalf("settings: %s", line)
					}
				}
				starts, _ := os.ReadFile(filepath.Join(dir, "starts"))
				expected := 1
				if scenario == "rollover" {
					expected = 2
				}
				if strings.Count(string(starts), "start") != expected {
					t.Fatalf("starts: %s", starts)
				}
			}
			entries, _ := os.ReadDir(filepath.Join(dir, ".agent-goal"))
			if len(entries) != 1 || entries[0].Name() != "agent-goal.json" {
				t.Fatalf("unexpected goal state: %v", entries)
			}
		})
	}
	dir := workspaceTestDir(t)
	os.WriteFile(filepath.Join(dir, "agent-goal.json"), []byte(`{}`), 0600)
	goal := filepath.Join(dir, "goal.md")
	os.WriteFile(goal, []byte("goal"), 0600)
	if err := Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"run", "test", "--workspace", dir}); err == nil || !strings.Contains(err.Error(), "setup") {
		t.Fatalf("run missing nested config: %v", err)
	}
	if err := Run([]string{"check", "--workspace", dir}); err == nil || !strings.Contains(err.Error(), "setup") {
		t.Fatalf("missing config: %v", err)
	}
}

func TestCheckProcess(t *testing.T) {
	if dir := os.Getenv("AG_CHECK_WORKSPACE"); dir != "" {
		if err := Run([]string{"check", "--workspace", dir}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		os.Exit(0)
	}
}

func TestCheckLauncherProgressAndRejection(t *testing.T) {
	for _, scenario := range []string{"ok", "rollover", "launch"} {
		t.Run(scenario, func(t *testing.T) {
			dir := workspaceTestDir(t)
			fake := filepath.Join(dir, "fake.py")
			if err := os.WriteFile(fake, []byte(checkFake), 0600); err != nil {
				t.Fatal(err)
			}
			command := []string{"python3", fake, scenario}
			if scenario == "launch" {
				command = []string{"python3", "-c", "raise SystemExit(1)"}
			}
			cfg := map[string]interface{}{"agent": map[string]interface{}{"acp": command}, "planner": map[string]interface{}{}, "worker": map[string]interface{}{}, "guard": map[string]interface{}{}}
			b, _ := json.Marshal(cfg)
			os.WriteFile(configPath(dir), b, 0600)
			cmd := exec.Command(os.Args[0], "-test.run=^TestCheckProcess$")
			cmd.Env = append(os.Environ(), "AG_CHECK_WORKSPACE="+dir)
			var out, stderr bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &stderr
			err := cmd.Run()
			starts := 1
			ready := 1
			if scenario == "rollover" {
				starts, ready = 2, 2
			}
			if scenario == "launch" {
				ready = 0
				if err == nil || !strings.Contains(stderr.String(), "check planner (launch_initialize)") {
					t.Fatalf("error: %v %s", err, stderr.String())
				}
			} else if err != nil || out.String() != "check planner: passed\ncheck worker: passed\ncheck guard: passed\n" {
				t.Fatalf("stdout=%q stderr=%q err=%v", out.String(), stderr.String(), err)
			}
			if strings.Count(stderr.String(), "starting ACP launcher\n") != starts || strings.Count(stderr.String(), "ACP launcher ready (") != ready {
				t.Fatalf("progress: %q", stderr.String())
			}
		})
	}
	for _, value := range []string{`"command":null`, `"command":[]`, `"adapter":""`, `"adapter":null`, `"Command":[]`, `"Adapter":"acp"`} {
		t.Run(value, func(t *testing.T) {
			dir := workspaceTestDir(t)
			marker := filepath.Join(dir, "started")
			cfg := fmt.Sprintf(`{"agent":{"acp":["/bin/sh","-c","touch %s"]},"planner":{%s},"worker":{},"guard":{}}`, marker, value)
			os.WriteFile(configPath(dir), []byte(cfg), 0600)
			if err := checkWorkspace(dir); err == nil || !strings.Contains(err.Error(), "role-level") {
				t.Fatalf("error: %v", err)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatalf("launcher started: %v", err)
			}
		})
	}
	dir := workspaceTestDir(t)
	os.WriteFile(configPath(dir), []byte(`{"planner":{},"worker":{},"guard":{}}`), 0600)
	if err := checkWorkspace(dir); err == nil || !strings.Contains(err.Error(), "ACP command") {
		t.Fatalf("missing launcher: %v", err)
	}
}
