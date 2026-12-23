package agentgoal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReview060FinalCloseDrain(t *testing.T) {
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "shared-runner-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	script := `import json,sys,os
n=0
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id')
 if method=='initialize': r={'protocolVersion':1,'agentCapabilities':{'sessionCapabilities':{'close':{}}}}
 elif method=='session/new':
  n+=1; r={'sessionId':str(n),'configOptions':[]}
 elif method=='session/prompt':
  with open('prompts','a') as f: f.write(str(n)+'\n')
  v={'outcome':'complete' if n==1 else 'verified','summary':'ok','assignment':'','evidence':'checked','reason':'','artifacts':['goal.md'] if n==1 else []}
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':str(n),'update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':json.dumps(v)}}}}),flush=True); r={'stopReason':'end_turn'}
 elif method=='session/close':
  r={}
  if n==2:
   os.write(sys.stdout.fileno(), (json.dumps({'jsonrpc':'2.0','id':i,'result':r})+'\nmalformed late frame\n').encode())
   continue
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
	if err = os.WriteFile(filepath.Join(dir, "agent-goal.json"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	if err = Run([]string{"register", "test", goal, "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	if err = Run([]string{"run", "test", "--workspace", dir}); err == nil || !strings.Contains(err.Error(), "unexpected ACP output during connection close") {
		t.Fatalf("fixture did not deliver late frame before Close: %v", err)
	}
	state, err := load(filepath.Join(dir, ".agent-goal", "test", "state.json"))
	if err != nil || state.Status != "complete" || len(state.Journal) != 2 {
		t.Fatalf("state=%+v err=%v", state, err)
	}
	if state.Journal[0].Outcome != "complete" || state.Journal[1].Outcome != "verified" {
		t.Fatalf("journal: %+v", state.Journal)
	}
	if err := Run([]string{"run", "test", "--workspace", dir}); err != nil {
		t.Fatal(err)
	}
	prompts, err := os.ReadFile(filepath.Join(dir, "prompts"))
	if err != nil || string(prompts) != "1\n2\n" {
		t.Fatalf("prompts %q: %v", prompts, err)
	}
}
