package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	var model, effort string
	options := func() string {
		modelOptions := `[{"value":"old"},{"value":"new"}]`
		if kind == "drift-choice" && effort == "high" {
			modelOptions = `[{"value":"old"}]`
		}
		effortID, effortOptions := "effort-old", `[{"value":"low"},{"value":"medium"}]`
		if model == "new" || effort == "high" {
			effortID, effortOptions = "effort-new", `[{"value":"low"},{"value":"medium"},{"value":"high"}]`
		}
		return fmt.Sprintf(`[{"id":"model","category":"model","type":"select","currentValue":%q,"options":%s},{"id":%q,"category":"thought_level","type":"select","currentValue":%q,"options":%s}]`, model, modelOptions, effortID, effort, effortOptions)
	}
	for scan.Scan() {
		var m struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
			Params struct {
				Value    string `json:"value"`
				ConfigID string `json:"configId"`
			} `json:"params"`
		}
		_ = json.Unmarshal(scan.Bytes(), &m)
		switch m.Method {
		case "initialize":
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":1,"agentCapabilities":{"sessionCapabilities":{"close":{}}}}}`+"\n", m.ID)
		case "session/new":
			n++
			model, effort = "old", "low"
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"sessionId":"s%d","configOptions":%s}}`+"\n", m.ID, n, options())
		case "session/set_config_option":
			switch m.Params.ConfigID {
			case "model":
				if m.Params.Value != "new" || model != "old" || effort != "low" {
					os.Exit(7)
				}
				model = m.Params.Value
			case "effort-old":
				if m.Params.Value != "medium" || model != "old" {
					os.Exit(7)
				}
				effort = m.Params.Value
			case "effort-new":
				if m.Params.Value != "high" || model != "new" || effort != "low" {
					os.Exit(7)
				}
				switch kind {
				case "setter-refusal":
					fmt.Printf(`{"jsonrpc":"2.0","id":%d,"error":{"code":-32602,"message":"setter refused"}}`+"\n", m.ID)
					continue
				case "setter-malformed":
					fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"configOptions":{}}}`+"\n", m.ID)
					continue
				case "setter-ineffective":
					break
				case "drift":
					model, effort = "old", m.Params.Value
				default:
					effort = m.Params.Value
				}
			default:
				os.Exit(7)
			}
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"configOptions":%s}}`+"\n", m.ID, options())
		case "session/prompt":
			if marker := os.Getenv("ACP_PROMPT_MARKER"); marker != "" {
				_ = os.WriteFile(marker, []byte(model+"/"+effort), 0600)
			}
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
	for _, kind := range []string{"ok", "unsupported", "failure"} {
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
				var tm Timing
				req.OnTiming = func(x Timing) { tm = x }
				result, err := c.Run(context.Background(), req)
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

func TestDependentOptionsBeforePrompt(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := workspaceTempDir(t)
	for _, tc := range []struct {
		name, kind, model, effort, wantSettings, wantErr string
	}{
		{"refresh", "refresh", "new", "high", "new/high", ""},
		{"model-only", "refresh", "new", "", "new/low", ""},
		{"effort-only", "refresh", "", "medium", "old/medium", ""},
		{"unavailable-model", "refresh", "NEW", "high", "", `ACP model "NEW" unavailable; choices: old, new`},
		{"unavailable-after-model", "refresh", "new", "max", "", `ACP thought_level "max" unavailable; choices: low, medium, high`},
		{"unavailable-without-model", "refresh", "", "high", "", `ACP thought_level "high" unavailable; choices: low, medium`},
		{"drift", "drift", "new", "high", "", `ACP model "new" is not effective`},
		{"drift-choice", "drift-choice", "new", "high", "", `ACP model "new" is not effective`},
		{"setter-refusal", "setter-refusal", "new", "high", "", "setter refused"},
		{"setter-malformed", "setter-malformed", "new", "high", "", "cannot unmarshal object"},
		{"setter-ineffective", "setter-ineffective", "new", "high", "", `ACP thought_level "high" was not applied`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			marker := filepath.Join(dir, tc.name)
			req := Request{Command: []string{"env", "ACP_SLICE=" + tc.kind, "ACP_PROMPT_MARKER=" + marker, exe, "-test.run=^TestSliceFake$"}, Workspace: dir, Model: tc.model, ReasoningEffort: tc.effort}
			c, err := Open(req)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			result, err := c.Run(ctx, req)
			settings, markerErr := os.ReadFile(marker)
			if tc.wantErr == "" {
				if err != nil || !result.PromptSent || markerErr != nil || string(settings) != tc.wantSettings {
					t.Fatalf("result=%+v err=%v settings=%q marker error=%v", result, err, settings, markerErr)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) || result.PromptSent || !os.IsNotExist(markerErr) {
				t.Fatalf("result=%+v err=%v marker error=%v", result, err, markerErr)
			}
		})
	}
}
