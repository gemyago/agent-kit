package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSliceFake(t *testing.T) {
	kind := os.Getenv("ACP_SLICE")
	if kind == "" {
		return
	}
	scan := bufio.NewScanner(os.Stdin)
	n := 0
	mode := "read-only"
	option := func() string {
		if kind == "missing" {
			return `[]`
		}
		return fmt.Sprintf(`[{"id":"m","category":"mode","type":"select","currentValue":%q,"options":[{"value":"read-only"},{"value":"workspace-write"}]}]`, mode)
	}
	for scan.Scan() {
		var m struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
			Params struct {
				Value string `json:"value"`
			} `json:"params"`
		}
		_ = json.Unmarshal(scan.Bytes(), &m)
		switch m.Method {
		case "initialize":
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":1,"agentCapabilities":{"sessionCapabilities":{"close":{}}}}}`+"\n", m.ID)
		case "session/new":
			n++
			mode = "read-only"
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"sessionId":"s%d","configOptions":%s}}`+"\n", m.ID, n, option())
		case "session/set_config_option":
			mode = m.Params.Value
			if kind == "drift" {
				mode = "read-only"
			}
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"configOptions":%s}}`+"\n", m.ID, option())
		case "session/prompt":
			fmt.Printf(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s%d","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"{}"}}}}`+"\n", n)
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"stopReason":"end_turn"}}`+"\n", m.ID)
		case "session/close":
			if kind == "unsupported" {
				fmt.Printf(`{"jsonrpc":"2.0","id":%d,"error":{"code":-32601,"message":"unavailable"}}`+"\n", m.ID)
			} else if kind == "failure" {
				fmt.Printf(`{"jsonrpc":"2.0","id":%d,"error":{"code":-32603,"message":"failed"}}`+"\n", m.ID)
			} else {
				fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{}}`+"\n", m.ID)
			}
		}
	}
	os.Exit(0)
}
func TestSliceLifecycle(t *testing.T) {
	exe, _ := os.Executable()
	dir, _ := filepath.Abs(".")
	for _, kind := range []string{"ok", "missing", "drift", "unsupported", "failure"} {
		t.Run(kind, func(t *testing.T) {
			req := Request{Command: []string{"env", "ACP_SLICE=" + kind, exe, "-test.run=^TestSliceFake$"}, Workspace: dir}
			c, e := Open(req)
			if e != nil {
				t.Fatal(e)
			}
			defer c.Close()
			c.openDuration = time.Second
			count := 14
			if kind != "ok" {
				count = 3
			}
			for i := 0; i < count; i++ {
				req.Mode = "read-only"
				if i == 1 || kind == "drift" {
					req.Mode = "workspace-write"
				}
				var tm Timing
				req.OnTiming = func(x Timing) { tm = x }
				result, err := c.Run(context.Background(), req)
				if kind == "missing" || kind == "drift" {
					if err == nil || result.PromptSent {
						t.Fatalf("mode failure: %+v %v", result, err)
					}
					break
				}
				if kind == "failure" {
					if err == nil || !result.PromptSent {
						t.Fatalf("close failure: %+v %v", result, err)
					}
					if tm.Complete || tm.Stage != "session_close" || tm.SessionClose <= 0 {
						t.Fatalf("close failure timing: %+v", tm)
					}
					if _, e = c.Run(context.Background(), req); e == nil {
						t.Fatal("failed connection reused")
					}
					break
				}
				if kind == "unsupported" && i == 2 {
					if err == nil {
						t.Fatal("expected limit")
					}
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if i == 0 && tm.LaunchInitialize < time.Second {
					t.Fatal("open not charged")
				}
				if i > 0 && tm.LaunchInitialize >= time.Second {
					t.Fatal("open charged twice")
				}
			}
		})
	}
}
