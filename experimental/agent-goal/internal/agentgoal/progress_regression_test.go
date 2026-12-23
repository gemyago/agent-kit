package agentgoal

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunnerProcess(t *testing.T) {
	if dir := os.Getenv("AG_TEST_WORKSPACE"); dir != "" {
		args := []string{"run", "test", "--workspace", dir}
		if extra := os.Getenv("AG_TEST_ARGS"); extra != "" {
			var more []string
			if err := json.Unmarshal([]byte(extra), &more); err != nil {
				panic(err)
			}
			args = append(args, more...)
		}
		if err := Run(args); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		os.Exit(0)
	}
}

func TestRunnerProgressAndCancellation(t *testing.T) {
	base, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"success", "permission", "plain"} {
		t.Run(mode, func(t *testing.T) {
			dir, err := os.MkdirTemp(base, "runner-regression-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(dir)
			script := `import json,sys,os,time
mode,root=sys.argv[1:]
def gate(name):
 open(os.path.join(root,name), 'w').close()
 while not os.path.exists(os.path.join(root,name+'-release')): time.sleep(.005)
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id')
 if method=='initialize':
  gate('setup'); r={'protocolVersion':1,'agentCapabilities':{}}
 elif method=='session/new':
  n=globals().get('n',0)+1; r={'sessionId':str(n),'configOptions':[]}
 elif method=='session/prompt':
  if n==2:
   value={'outcome':'verified','summary':'verified','assignment':'','evidence':'checked','reason':'','artifacts':[]}
   print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(value)}}}}),flush=True)
   print(json.dumps({'jsonrpc':'2.0','id':i,'result':{'stopReason':'end_turn'}}),flush=True); continue
  gate('prompt')
  if mode=='permission':
   print(json.dumps({'jsonrpc':'2.0','id':99,'method':'session/request_permission','params':{}}),flush=True)
   reply=json.loads(sys.stdin.readline())
   open(os.path.join(root,'reply.json'),'w').write(json.dumps(reply))
  if mode!='success': r={'stopReason':'cancelled'}
  else:
   value={'outcome':'complete','summary':'ready','assignment':'','evidence':'checked','reason':'','artifacts':[]}
   print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(value)}}}}),flush=True)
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
			cfg := map[string]interface{}{"agent": map[string]interface{}{"acp": []string{"python3", path, mode, dir}}, "planner": map[string]interface{}{}, "worker": map[string]interface{}{}, "guard": map[string]interface{}{}}
			b, _ := json.Marshal(cfg)
			os.WriteFile(configPath(dir), b, 0600)
			if err := Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
				t.Fatal(err)
			}
			out, _ := os.Create(filepath.Join(dir, "out"))
			defer out.Close()
			stderr, _ := os.Create(filepath.Join(dir, "err"))
			defer stderr.Close()
			cmd := exec.Command(os.Args[0], "-test.run=^TestRunnerProcess$")
			cmd.Env = append(os.Environ(), "AG_TEST_WORKSPACE="+dir)
			cmd.Stdout = out
			cmd.Stderr = stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			defer func() {
				if cmd.ProcessState == nil {
					cmd.Process.Kill()
					<-done
				}
			}()
			read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
			wait := func(name string) {
				t.Helper()
				deadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(deadline) {
					if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
						return
					}
					time.Sleep(5 * time.Millisecond)
				}
				t.Fatalf("timed out waiting for %s: %s", name, read("err"))
			}
			wait("setup")
			first := "starting ACP launcher\n"
			if read("err") != first || read("out") != "" {
				t.Fatalf("setup output: %q %q", read("err"), read("out"))
			}
			os.WriteFile(filepath.Join(dir, "setup-release"), nil, 0600)
			wait("prompt")
			if !strings.HasPrefix(read("err"), first+"ACP launcher ready (") || !strings.Contains(read("err"), "round 1 planner: opening ACP session\nround 1 planner: waiting for result (session setup ") || read("out") != "" {
				t.Fatalf("prompt output: %q %q", read("err"), read("out"))
			}
			os.WriteFile(filepath.Join(dir, "prompt-release"), nil, 0600)
			select {
			case err = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("runner did not finish")
			}
			state, e := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
			if e != nil {
				t.Fatal(e)
			}
			prefix := filepath.Join(dir, ".agent-goal", "test", "rounds", "0001", "01-planner-")
			if mode == "success" {
				expected := fmt.Sprintf("planner: complete - ready (%s)\nguard: verified - verified (%s)\n", prefix, filepath.Join(dir, ".agent-goal", "test", "rounds", "0001", "02-guard-"))
				if err != nil || read("out") != expected || state.Status != "complete" {
					t.Fatalf("success: %v %q %+v", err, read("out"), state)
				}
				return
			}
			if err == nil || read("out") != "" || state.Status != "paused" || state.Phase != "planner" || state.Round != 1 || state.Attempt != 2 || state.Reconcile || state.InFlight != nil || len(state.Journal) != 1 {
				t.Fatalf("cancellation: %v %q %+v", err, read("out"), state)
			}
			j := state.Journal[0]
			if j.Role != "planner" || j.Round != 1 || j.Attempt != 1 || j.Outcome != "failed" || len(j.References) != 3 {
				t.Fatalf("journal: %+v", j)
			}
			for _, ref := range j.References {
				if _, e := os.Stat(ref); e != nil {
					t.Fatal(e)
				}
			}
			raw, _ := os.ReadFile(prefix + "stdout.log")
			diag, _ := os.ReadFile(prefix + "diagnostics.log")
			if !strings.Contains(string(raw), `"cancelled"`) || strings.Contains(state.Reason, "permission request was declined") != (mode == "permission") || strings.Contains(string(diag), "permission request cancelled") != (mode == "permission") {
				t.Fatalf("reason=%q raw=%s diagnostics=%s", state.Reason, raw, diag)
			}
			if mode == "permission" {
				var reply struct {
					ID     int `json:"id"`
					Result struct {
						Outcome struct {
							Outcome string `json:"outcome"`
						} `json:"outcome"`
					} `json:"result"`
				}
				if e := json.Unmarshal([]byte(read("reply.json")), &reply); e != nil || reply.ID != 99 || reply.Result.Outcome.Outcome != "cancelled" {
					t.Fatalf("reply: %s %v", read("reply.json"), e)
				}
			}
		})
	}
}
