package agentgoal

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestExitHookAndProgress(t *testing.T) {
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		shared bool
		mode   string
		hook   bool
		want   string
		fail   bool
	}{
		{"complete-shared", true, "complete", true, "complete", false},
		{"pause", true, "pause", true, "paused", false},
		{"early", true, "early", true, "failed", true},
		{"late-close", true, "late", true, "failed", true},
		{"no-hook", true, "complete", false, "", false},
		{"hook-fails", true, "hook-fails", true, "complete", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, err := os.MkdirTemp(root, "exit-progress-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			fake := `import json,sys,os
mode=sys.argv[1]; n=0
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id')
 if method=='initialize': r={'protocolVersion':1,'agentCapabilities':{'sessionCapabilities':{'close':{}}}}
 elif method=='session/new':
  n+=1; r={'sessionId':str(n),'configOptions':[]}
 elif method=='session/prompt':
  with open('prompts','a') as f: f.write(str(n)+'\n')
  text=m['params']['prompt'][0]['text']; role=json.loads(text[text.rfind('\n\n')+2:])['role']
  outcome=('blocked' if mode=='pause' else 'complete') if role=='planner' else 'verified'
  v={'outcome':outcome,'summary':'ok','assignment':'','evidence':'checked','reason':'pause' if outcome=='blocked' else '','artifacts':[]}
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(v)}}}}),flush=True); r={'stopReason':'end_turn'}
 elif method=='session/close':
  r={}
  if mode=='late' and n==2:
   os.write(sys.stdout.fileno(), (json.dumps({'jsonrpc':'2.0','id':i,'result':r})+'\nmalformed late frame\n').encode()); continue
 else: continue
 print(json.dumps({'jsonrpc':'2.0','id':i,'result':r}),flush=True)
`
			path := filepath.Join(dir, "fake.py")
			os.WriteFile(path, []byte(fake), 0600)
			goal := filepath.Join(dir, "goal.md")
			os.WriteFile(goal, []byte("goal"), 0600)
			command := []string{"python3", path, tc.mode}
			cfg := map[string]interface{}{"planner": map[string]interface{}{}, "worker": map[string]interface{}{}, "guard": map[string]interface{}{}}
			if tc.shared {
				cfg["agent"] = map[string]interface{}{"acp": command}
			} else {
				for _, role := range []string{"planner", "worker", "guard"} {
					cfg[role] = map[string]interface{}{"command": command}
				}
			}
			b, _ := json.Marshal(cfg)
			os.WriteFile(configPath(dir), b, 0600)
			if err := Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
				t.Fatal(err)
			}
			hook := filepath.Join(dir, "hook")
			script := `#!/usr/bin/env python3
import os,json,fcntl
root=os.environ['AGENT_GOAL_WORKSPACE']
with open(os.path.join(root,'.agent-goal','run.lock'),'a') as lock:
 fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
 with open(os.path.join(root,'calls'),'a') as out:
  out.write(json.dumps([os.environ['AGENT_GOAL_ID'],root,os.environ['AGENT_GOAL_OUTCOME'],json.load(open(os.path.join(root,'.agent-goal','test','state.json')))['status']])+'\n')
` + fmt.Sprintf("\nraise SystemExit(%d)\n", map[bool]int{true: 3, false: 0}[tc.mode == "hook-fails"])
			os.WriteFile(hook, []byte(script), 0700)
			args := []string{}
			if tc.hook {
				args = append(args, "--on-exit", hook)
			}
			if tc.mode == "early" {
				args = append(args, "--rounds", "0")
			}
			encoded, _ := json.Marshal(args)
			cmd := exec.Command(os.Args[0], "-test.run=^TestRunnerProcess$")
			cmd.Env = append(os.Environ(), "AG_TEST_WORKSPACE="+dir, "AG_TEST_ARGS="+string(encoded))
			output, err := cmd.CombinedOutput()
			out := string(output)
			if (err != nil) != tc.fail {
				t.Fatalf("err=%v output=%s", err, out)
			}
			calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
			if tc.hook {
				var v []string
				if strings.Count(string(calls), "\n") != 1 || json.Unmarshal([]byte(strings.TrimSpace(string(calls))), &v) != nil || len(v) != 4 || v[0] != "test" || v[1] != dir || v[2] != tc.want {
					t.Fatalf("calls=%s output=%s", calls, out)
				}
				if tc.mode == "late" && v[3] != "complete" {
					t.Fatalf("late state %v", v)
				}
			} else if len(calls) != 0 {
				t.Fatalf("unexpected calls %s", calls)
			}
			if tc.mode == "late" {
				if !strings.Contains(out, "unexpected ACP output during connection close") {
					t.Fatalf("missing close error: %s", out)
				}
				state, err := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
				if err != nil || state.Status != "complete" || len(state.Journal) != 2 || state.Journal[0].Outcome != "complete" || state.Journal[1].Outcome != "verified" {
					t.Fatalf("state=%+v err=%v", state, err)
				}
				if err := Run([]string{"run", "test", "--workspace", dir}); err != nil {
					t.Fatal(err)
				}
				prompts, err := os.ReadFile(filepath.Join(dir, "prompts"))
				if err != nil || string(prompts) != "1\n2\n" {
					t.Fatalf("prompts %q: %v", prompts, err)
				}
			}
			if tc.mode == "hook-fails" && !strings.Contains(out, "on-exit hook:") {
				t.Fatalf("missing hook failure: %s", out)
			}
			if tc.mode == "early" {
				return
			}
			starts := 1
			if !tc.shared {
				starts = 2
			}
			if tc.mode == "pause" {
				starts = 1
			}
			if strings.Count(out, "starting ACP launcher\n") != starts || strings.Count(out, "ACP launcher ready (") != starts || strings.Contains(out, " timing: ") || strings.Contains(out, "attempt 1 planner:") {
				t.Fatalf("progress: %s", out)
			}
			re := regexp.MustCompile(`(?s)starting ACP launcher\nACP launcher ready \([^)]+\)\nround 1 planner: opening ACP session\nround 1 planner: waiting for result \(session setup [^)]+\)`)
			if !re.MatchString(out) {
				t.Fatalf("order: %s", out)
			}
			diag, _ := os.ReadFile(filepath.Join(dir, ".agent-goal", "test", "rounds", "0001", "01-planner-diagnostics.log"))
			if !strings.Contains(string(diag), `"prompt_ns":`) || !strings.Contains(string(diag), `"session_close_ns":`) {
				t.Fatalf("timing %s", diag)
			}
		})
	}
}
