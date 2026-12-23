package acp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReview059OptionDrift(t *testing.T) {
	root, _ := filepath.Abs("../../../../tmp")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "option-drift-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	script := `import json,sys
bad=sys.argv[1]=='bad'
def opts(stage, mode='read-only'):
 return [{'id':'model','category':'model','type':'select','currentValue':'new' if stage>=1 else 'old','options':[{'value':'new'}]}, {'id':'effort','category':'thought_level','type':'select','currentValue':'high' if stage>=2 else 'low','options':[{'value':'high'}]}, {'id':['mode-old','mode-model','mode-final'][stage],'category':'mode','type':'select','currentValue':mode,'options':[{'value':'read-only'},{'value':'workspace-write'}]}]
for line in sys.stdin:
 m=json.loads(line); method=m.get('method'); i=m.get('id'); p=m.get('params',{})
 if method=='initialize': r={'protocolVersion':1}
 elif method=='session/new': r={'sessionId':'s','configOptions':opts(0)}
 elif method=='session/set_config_option':
  config=p['configId']; value=p['value']
  if config=='model' and value=='new': r={'configOptions':opts(1)}
  elif config=='effort' and value=='high': r={'configOptions':opts(2)}
  elif config=='mode-final' and value=='workspace-write': r={'configOptions':opts(2, 'read-only' if bad else value)}
  else: sys.exit(7)
 elif method=='session/prompt':
  open(sys.argv[2],'w').write('prompt')
  print(json.dumps({'jsonrpc':'2.0','method':'session/update','params':{'sessionId':'s','update':{'sessionUpdate':'agent_message_chunk','content':{'type':'text','text':'{}'}}}}),flush=True); r={'stopReason':'end_turn'}
 else: continue
 print(json.dumps({'jsonrpc':'2.0','id':i,'result':r}),flush=True)
`
	path := filepath.Join(dir, "fake.py")
	if err := os.WriteFile(path, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"ok", "bad"} {
		t.Run(kind, func(t *testing.T) {
			marker := filepath.Join(dir, kind)
			req := Request{Command: []string{"python3", path, kind, marker}, Workspace: dir, Model: "new", ReasoningEffort: "high", Mode: "workspace-write"}
			c, err := Open(req)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			result, err := c.Run(context.Background(), req)
			_, statErr := os.Stat(marker)
			if kind == "ok" {
				if err != nil || !result.PromptSent || statErr != nil {
					t.Fatalf("result=%+v err=%v marker=%v", result, err, statErr)
				}
			} else if err == nil || !strings.Contains(err.Error(), "mode") || result.PromptSent || !os.IsNotExist(statErr) {
				t.Fatalf("result=%+v err=%v marker=%v", result, err, statErr)
			}
		})
	}
}
