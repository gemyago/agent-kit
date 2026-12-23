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
	mode := "read-only"
	stage := 0
	setterFailure := strings.HasPrefix(kind, "setter-")
	dependentSettings := kind == "mode-dependencies" || kind == "mode-conflict" || strings.HasPrefix(kind, "mode-unlocks-") || setterFailure
	model, effort := "old", "low"
	option := func() string {
		if dependentSettings {
			modelOption := fmt.Sprintf(`{"id":"model","category":"model","type":"select","currentValue":%q,"options":[{"value":"old"},{"value":"new"}]},`, model)
			if kind == "mode-unlocks-model" && mode == "read-only" {
				modelOption = ""
			}
			effortOptions := `[{"value":"low"}]`
			if model == "new" {
				effortOptions = `[{"value":"low"},{"value":"high"}]`
			}
			return fmt.Sprintf(`[%s{"id":"effort","category":"thought_level","type":"select","currentValue":%q,"options":%s},{"id":"mode","category":"mode","type":"select","currentValue":%q,"options":[{"value":"read-only"},{"value":"workspace-write"}]}]`, modelOption, effort, effortOptions, mode)
		}
		if kind == "missing" {
			return `[]`
		}
		if kind == "refresh" || kind == "refresh-bad" {
			ids := []string{"mode-old", "mode-model", "mode-final"}
			model, effort := "old", "low"
			if stage >= 1 {
				model = "new"
			}
			if stage >= 2 {
				effort = "high"
			}
			return fmt.Sprintf(`[{"id":"model","category":"model","type":"select","currentValue":%q,"options":[{"value":"new"}]},{"id":"effort","category":"thought_level","type":"select","currentValue":%q,"options":[{"value":"high"}]},{"id":%q,"category":"mode","type":"select","currentValue":%q,"options":[{"value":"read-only"},{"value":"workspace-write"}]}]`, model, effort, ids[stage], mode)
		}
		return fmt.Sprintf(`[ {"id":"m","category":"mode","type":"select","currentValue":%q,"options":[{"value":"read-only"},{"value":"workspace-write"}]}]`, mode)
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
			mode = "read-only"
			if setterFailure {
				model = "new"
			}
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"sessionId":"s%d","configOptions":%s}}`+"\n", m.ID, n, option())
		case "session/set_config_option":
			if dependentSettings {
				switch m.Params.ConfigID {
				case "model":
					model, effort = m.Params.Value, "low"
					if kind == "mode-conflict" && mode == "workspace-write" {
						mode = "read-only"
					}
				case "effort":
					if mode == "read-only" {
						switch kind {
						case "setter-refusal":
							fmt.Printf(`{"jsonrpc":"2.0","id":%d,"error":{"code":-32602,"message":"setter refused"}}`+"\n", m.ID)
							continue
						case "setter-malformed":
							fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"configOptions":{}}}`+"\n", m.ID)
							continue
						}
						if kind == "setter-ineffective" {
							break
						}
					}
					effort = m.Params.Value
				case "mode":
					if mode == m.Params.Value {
						os.Exit(7)
					}
					mode, model, effort = m.Params.Value, "old", "low"
					if kind == "mode-unlocks-effort" || setterFailure {
						model = "new"
					}
				default:
					os.Exit(7)
				}
			} else if kind == "refresh" || kind == "refresh-bad" {
				switch m.Params.ConfigID {
				case "model":
					if m.Params.Value != "new" || stage != 0 {
						os.Exit(7)
					}
					stage = 1
				case "effort":
					if m.Params.Value != "high" || stage != 1 {
						os.Exit(7)
					}
					stage = 2
				case "mode-final":
					if m.Params.Value != "workspace-write" || stage != 2 {
						os.Exit(7)
					}
					mode = m.Params.Value
				default:
					os.Exit(7)
				}
			} else {
				mode = m.Params.Value
			}
			if kind == "drift" || kind == "refresh-bad" {
				mode = "read-only"
			}
			fmt.Printf(`{"jsonrpc":"2.0","id":%d,"result":{"configOptions":%s}}`+"\n", m.ID, option())
		case "session/prompt":
			if dependentSettings && (mode != "workspace-write" || model != "new" || effort != "high") {
				os.Exit(7)
			}
			if marker := os.Getenv("ACP_PROMPT_MARKER"); marker != "" {
				_ = os.WriteFile(marker, []byte("prompt"), 0600)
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

func TestDependentOptionsBeforePrompt(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := workspaceTempDir(t)
	for _, tc := range []struct {
		name, kind, model, effort, mode, wantErr string
	}{
		{"refresh", "refresh", "new", "high", "workspace-write", ""},
		{"refresh-bad", "refresh-bad", "new", "high", "workspace-write", "mode"},
		{"mode-dependencies", "mode-dependencies", "new", "high", "workspace-write", ""},
		{"mode-conflict", "mode-conflict", "new", "high", "workspace-write", "mode"},
		{"mode-unlocks-effort", "mode-unlocks-effort", "", "high", "workspace-write", ""},
		{"mode-unlocks-model", "mode-unlocks-model", "new", "high", "workspace-write", ""},
		{"unavailable-after-mode", "mode-unlocks-effort", "", "max", "workspace-write", `ACP thought_level "max" unavailable; choices: low, high`},
		{"unavailable-without-mode", "mode-unlocks-effort", "", "high", "", `ACP thought_level "high" unavailable; choices: low`},
		{"setter-refusal", "setter-refusal", "", "high", "workspace-write", "setter refused"},
		{"setter-malformed", "setter-malformed", "", "high", "workspace-write", "cannot unmarshal object"},
		{"setter-ineffective", "setter-ineffective", "", "high", "workspace-write", `ACP thought_level "high" was not applied`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			marker := filepath.Join(dir, tc.name)
			req := Request{Command: []string{"env", "ACP_SLICE=" + tc.kind, "ACP_PROMPT_MARKER=" + marker, exe, "-test.run=^TestSliceFake$"}, Workspace: dir, Model: tc.model, ReasoningEffort: tc.effort, Mode: tc.mode}
			c, err := Open(req)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			result, err := c.Run(ctx, req)
			_, statErr := os.Stat(marker)
			if tc.wantErr == "" {
				if err != nil || !result.PromptSent || statErr != nil {
					t.Fatalf("result=%+v err=%v marker=%v", result, err, statErr)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) || result.PromptSent || !os.IsNotExist(statErr) {
				t.Fatalf("result=%+v err=%v marker=%v", result, err, statErr)
			}
		})
	}
}
