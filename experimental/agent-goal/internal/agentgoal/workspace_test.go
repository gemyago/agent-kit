package agentgoal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	b, err := os.ReadFile(path)
	if err != nil || !json.Valid(b) {
		t.Fatalf("draft: %s %v", b, err)
	}
	if string(b) != draftConfig {
		t.Fatalf("unexpected draft: %s", b)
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
	b, _ = os.ReadFile(path)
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
	if string(b) != draftConfig {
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
opts=[{'id':k,'category':k,'type':'select','currentValue':'default','options':[{'value':x} for x in ([v, 'model2', 'model3'] if k=='model' else [v])]} for k,v in [('model','model1'),('thought_level','high'),('mode','safe')]]
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id'); p=m.get('params',{})
 if method=='initialize':
  with open('starts','a') as f: f.write('start\n')
  r={'protocolVersion':1,'agentCapabilities':{} if len(sys.argv)>1 and sys.argv[1]=='rollover' else {'sessionCapabilities':{'close':{}}}}
 elif method=='session/new':
  n+=1; r={'sessionId':str(n),'configOptions':opts}
 elif method=='session/set_config_option':
  for o in opts:
   if o['id']==p['configId']: o['currentValue']=p['value']
  if len(sys.argv)>1 and sys.argv[1] in ('drift','drift-unavailable') and p['configId']=='mode':
   opts[0]['currentValue']='default'
   if sys.argv[1]=='drift-unavailable': opts[0]['options']=[{'value':'default'}]
  r={'configOptions':opts}
 elif method=='session/prompt':
  with open('checks','a') as f: f.write(json.dumps({'session':n,'options':opts,'prompt':p})+'\n')
  reply={'reply':'bad' if len(sys.argv)>1 and sys.argv[1]=='bad' else 'ok'}
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(reply)}}}}),flush=True); r={'stopReason':'end_turn'}
 elif method=='session/close': r={}
 else: continue
 print(json.dumps({'jsonrpc':'2.0','id':i,'result':r}),flush=True)
`

func TestCheckWorkspace(t *testing.T) {
	for _, shared := range []bool{true} {
		for _, scenario := range []string{"ok", "rollover", "bad", "mode", "launch", "drift", "drift-unavailable"} {
			t.Run(strings.Join([]string{map[bool]string{true: "shared", false: "per-role"}[shared], scenario}, "/"), func(t *testing.T) {
				dir := workspaceTestDir(t)
				fake := filepath.Join(dir, "fake.py")
				os.WriteFile(fake, []byte(checkFake), 0600)
				command := []string{"python3", fake}
				if scenario == "bad" || scenario == "drift" || scenario == "drift-unavailable" || scenario == "rollover" {
					command = append(command, scenario)
				}
				if scenario == "launch" {
					command = []string{"python3", "-c", "raise SystemExit(1)"}
				}
				role := map[string]interface{}{"model": "model1", "reasoning_effort": "high", "mode": "safe", "timeout_seconds": 3}
				if scenario == "mode" {
					role["mode"] = "unavailable"
				}
				if !shared {
					role["command"] = command
				}
				worker := map[string]interface{}{}
				guard := map[string]interface{}{}
				for key, value := range role {
					worker[key] = value
					guard[key] = value
				}
				worker["model"] = "model2"
				guard["model"] = "model3"
				cfg := map[string]interface{}{"planner": role, "worker": worker, "guard": guard}
				if shared {
					cfg["agent"] = map[string]interface{}{"acp": command}
				}
				b, _ := json.Marshal(cfg)
				os.WriteFile(configPath(dir), b, 0600)
				err := Run([]string{"check", "--workspace", dir})
				passing := scenario == "ok" || scenario == "rollover" || scenario == "drift"
				if passing && err != nil {
					t.Fatal(err)
				}
				if !passing && (err == nil || !strings.Contains(err.Error(), "planner")) {
					t.Fatalf("error: %v", err)
				}
				if scenario == "drift-unavailable" {
					if !strings.Contains(err.Error(), `check planner (session_configuration): ACP model "model1" unavailable`) {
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
						if !strings.Contains(line, fmt.Sprintf(`"currentValue": "model%d"`, index+1)) || !strings.Contains(line, `"currentValue": "high"`) || !strings.Contains(line, `"currentValue": "safe"`) || !strings.Contains(line, "Do not use tools") {
							t.Fatalf("settings: %s", line)
						}
					}
					starts, _ := os.ReadFile(filepath.Join(dir, "starts"))
					expected := 3
					if shared {
						expected = 1
						if scenario == "rollover" {
							expected = 2
						}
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
