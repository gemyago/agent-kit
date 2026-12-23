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
)
func TestReview054SharedInterruptedWorker(t *testing.T) {
 base,_:=filepath.Abs("../../../../tmp"); os.MkdirAll(base,0700); dir,e:=os.MkdirTemp(base,"review054-"); if e!=nil {t.Fatal(e)}; defer os.RemoveAll(dir)
 script:=`import json,sys,os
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
 path:=filepath.Join(dir,"fake.py"); os.WriteFile(path,[]byte(script),0600); goal:=filepath.Join(dir,"goal.md"); os.WriteFile(goal,[]byte("goal"),0600)
 cfg,_:=json.Marshal(map[string]interface{}{"agent":map[string]interface{}{"acp":[]string{"python3",path}},"planner":map[string]interface{}{},"worker":map[string]interface{}{},"guard":map[string]interface{}{}}); os.WriteFile(filepath.Join(dir,"agent-goal.json"),cfg,0600)
 if e=Run([]string{"register","test",goal,"--workspace",dir}); e!=nil {t.Fatal(e)}
 exe,_:=os.Executable(); cmd:=exec.Command(exe,"-test.run=^TestRunnerProcess$"); cmd.Env=append(os.Environ(),"AG_TEST_WORKSPACE="+dir); cmd.Stdout=os.Stdout; cmd.Stderr=os.Stderr; if e=cmd.Start(); e!=nil {t.Fatal(e)}
 marker:=filepath.Join(dir,"worker-prompt"); deadline:=time.Now().Add(10*time.Second); for {if _,e=os.Stat(marker); e==nil {break}; if time.Now().After(deadline) {cmd.Process.Kill(); cmd.Wait(); t.Fatal("worker prompt not seen")}; time.Sleep(10*time.Millisecond)}
 cmd.Process.Signal(syscall.SIGTERM); cmd.Wait()
 state,e:=load(filepath.Join(dir,".agent-goal","test","state.json")); if e!=nil||!state.Reconcile {t.Fatalf("state=%+v err=%v",state,e)}
 if e=Run([]string{"run","test","--workspace",dir}); e==nil||!strings.Contains(e.Error(),"reconcil") {t.Fatalf("resume %v",e)}
 data,_:=os.ReadFile(marker); if string(data)!="prompt\n" {t.Fatalf("replayed %q",data)}
}
