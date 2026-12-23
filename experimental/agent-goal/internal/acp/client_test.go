package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFakeAgent(t *testing.T) {
	if os.Getenv("ACP_FAKE") != "yes" {
		return
	}
	mode := os.Getenv("ACP_MODE")
	scan := bufio.NewScanner(os.Stdin)
	respond := func(id any, result any) {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
		fmt.Println(string(b))
	}
	notify := func(session, kind, text string) {
		b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": session, "update": map[string]any{"sessionUpdate": kind, "content": map[string]any{"type": "text", "text": text}}}})
		fmt.Println(string(b))
	}
	options := func(effort string) []any {
		return []any{map[string]any{"id": "m", "category": "model", "type": "select", "currentValue": "luna", "options": []any{map[string]any{"value": "luna"}}}, map[string]any{"id": "e", "category": "thought_level", "type": "select", "currentValue": effort, "options": []any{map[string]any{"value": effort}}}}
	}
	for scan.Scan() {
		var m struct {
			ID     any            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		if json.Unmarshal(scan.Bytes(), &m) != nil {
			os.Exit(2)
		}
		switch m.Method {
		case "initialize":
			caps := map[string]any{}
			if mode == "append" {
				caps["systemPrompt"] = map[string]any{}
			}
			respond(m.ID, map[string]any{"protocolVersion": 1, "agentCapabilities": map[string]any{"sessionCapabilities": caps}})
		case "session/new":
			_, has := m.Params["systemPrompt"]
			if has != (mode == "append") {
				os.Exit(3)
			}
			respond(m.ID, map[string]any{"sessionId": "s", "configOptions": options("low")})
		case "session/set_config_option":
			if m.Params["configId"] == "m" {
				respond(m.ID, map[string]any{"configOptions": options("high")})
			} else {
				respond(m.ID, map[string]any{"configOptions": options("high")})
			}
		case "session/prompt":
			p := m.Params["prompt"].([]any)[0].(map[string]any)["text"].(string)
			if mode != "append" && !strings.Contains(p, "trusted instruction") {
				os.Exit(4)
			}
			if mode == "cancel" {
				continue
			}
			if mode == "notification" {
				fmt.Println(`{"jsonrpc":"2.0","method":"_extension/event","params":{"x":1}}`)
				fmt.Println(`{"jsonrpc":"2.0","id":null,"method":"_extension/request","params":{}}`)
				if !scan.Scan() || !strings.Contains(scan.Text(), `"code":-32601`) || !strings.Contains(scan.Text(), `"id":null`) {
					os.Exit(6)
				}
			}
			if mode == "malformed-notification" {
				fmt.Println(`{"jsonrpc":"2.0","method":"_extension/event","params":42}`)
			}
			if mode == "permission-overflow" {
				fmt.Fprint(os.Stderr, strings.Repeat("x", limit+1))
			}
			if mode == "permission" || mode == "permission-overflow" || mode == "permission-cancelled" {
				fmt.Println(`{"jsonrpc":"2.0","id":99,"method":"session/request_permission","params":{}}`)
				if !scan.Scan() || !strings.Contains(scan.Text(), `"cancelled"`) {
					os.Exit(5)
				}
			}
			if mode == "permission-cancelled" || mode == "plain-cancelled" {
				respond(m.ID, map[string]any{"stopReason": "cancelled"})
				continue
			}
			fmt.Println(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"tool_call","toolCallId":"exec-1","kind":"execute","status":"in_progress","content":[{"type":"terminal","terminalId":"exec-1"}]}}}`)
			fmt.Println(`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"agent_thought_chunk","content":[{"type":"text","text":"ignored"}]}}}`)
			if mode == "prose" {
				notify("s", "agent_message_chunk", "I reviewed the request.\n\n")
			}
			notify("s", "agent_thought_chunk", "wrong")
			if mode == "bad" {
				notify("s", "agent_message_chunk", `{"ok":`)
			} else {
				notify("s", "agent_message_chunk", `{"ok":`)
				notify("s", "agent_message_chunk", `true}`)
			}
			respond(m.ID, map[string]any{"stopReason": "end_turn"})
		case "session/cancel":
			fmt.Fprintln(os.Stderr, "cancel received")
			os.Exit(0)
		}
	}
	os.Exit(0)
}

func TestSessionRequestsAndDiagnostics(t *testing.T) {
	base := filepath.Join("..", "..", "..", "..", "tmp")
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(base, "acp-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	dir, err = filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, mode, model, effort string
		wantErr, wantSent         bool
	}{{"fallback", "fallback", "", "", false, true}, {"prose", "prose", "", "", false, true}, {"append and refreshed options", "append", "luna", "high", false, true}, {"unsupported", "fallback", "missing", "", true, false}, {"permission", "permission", "", "", false, true}, {"permission overflow", "permission-overflow", "", "", true, true}, {"unknown notification and request", "notification", "", "", false, true}, {"malformed notification", "malformed-notification", "", "", true, true}, {"invalid", "bad", "", "", true, true}, {"permission cancelled", "permission-cancelled", "", "", true, true}, {"plain cancelled", "plain-cancelled", "", "", true, true}, {"cancel", "cancel", "", "", true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			var out, stderr, diagnostics bytes.Buffer
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if tc.mode == "cancel" {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 200*time.Millisecond)
			}
			defer cancel()
			var timing Timing
			req := Request{OnTiming: func(t Timing) { timing = t }, Command: []string{"env", "ACP_FAKE=yes", "ACP_MODE=" + tc.mode, exe, "-test.run=^TestFakeAgent$"}, Workspace: dir, Instructions: "trusted instruction", Schema: "{}", Content: "goal", Model: tc.model, ReasoningEffort: tc.effort, Stdout: &out, Stderr: &stderr, Diagnostics: &diagnostics}
			c, e := Open(req)
			if e != nil {
				t.Fatal(e)
			}
			r, e := c.Run(ctx, req)
			if closeErr := c.Close(); closeErr != nil && e == nil {
				e = closeErr
			}
			if timing.Processes != 1 || timing.Sessions != 1 || timing.LaunchInitialize <= 0 || timing.SessionCreation <= 0 || timing.SessionConfiguration <= 0 {
				t.Fatalf("missing setup timing: %+v", timing)
			}
			if tc.mode == "unsupported" && (timing.Stage != "session_configuration" || timing.Complete || timing.Prompt != 0) {
				t.Fatalf("partial timing: %+v", timing)
			}
			if !tc.wantErr && (timing.Stage != "complete" || !timing.Complete || timing.Prompt <= 0) {
				t.Fatalf("completed timing: %+v", timing)
			}
			if (e != nil) != tc.wantErr || r.PromptSent != tc.wantSent {
				t.Fatalf("result %+v error %v stderr %s", r, e, stderr.String())
			}
			if tc.mode == "permission-cancelled" && (e == nil || !strings.Contains(e.Error(), "permission request was declined") || !strings.Contains(diagnostics.String(), "permission request cancelled")) {
				t.Fatalf("missing permission context: %v %s", e, diagnostics.String())
			}
			if tc.mode == "plain-cancelled" && (e == nil || strings.Contains(e.Error(), "permission")) {
				t.Fatalf("unexpected permission context: %v", e)
			}
			if !tc.wantErr && string(r.JSON) != `{"ok":true}` {
				t.Fatalf("result %s", r.JSON)
			}
			if !strings.Contains(out.String(), `"jsonrpc"`) {
				t.Fatalf("missing raw frames: %q", out.String())
			}
			if tc.mode == "prose" && (!strings.Contains(out.String(), `"terminalId":"exec-1"`) || stderr.Len() != 0) {
				t.Fatalf("raw frames or separate stderr lost: stdout %q stderr %q", out.String(), stderr.String())
			}
			if tc.mode == "cancel" && !strings.Contains(stderr.String(), "cancel received") {
				t.Fatalf("missing cancellation: %s", stderr.String())
			}
			if tc.mode == "permission-overflow" && (stderr.Len() != limit || stderr.String() != strings.Repeat("x", limit)) {
				t.Fatalf("stderr exceeds limit: %d", stderr.Len())
			}
			if tc.mode == "permission" && stderr.Len() != 0 {
				t.Fatalf("stderr contains client diagnostics: %q", stderr.String())
			}
			if (tc.mode == "permission" || tc.mode == "permission-overflow") && !strings.Contains(diagnostics.String(), "permission request cancelled") {
				t.Fatalf("missing permission diagnostic: %s", diagnostics.String())
			}
		})
	}
}

func TestExtractResult(t *testing.T) {
	for _, tc := range []struct {
		input, want string
		bad         bool
	}{
		{`{"a":{"b":1}}`, `{"a":{"b":1}}`, false},
		{"Review complete.\n{\"a\":1}", `{"a":1}`, false},
		{"Result:\n```json\n{\"a\":1}\n```", `{"a":1}`, false},
		{`{"a":1} {"b":2}`, "", true},
		{`{"a":1} trailing prose`, "", true},
		{`{"a":`, "", true},
		{`{"a": {"b":1}`, "", true},
		{`no result`, "", true},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := extractResult([]byte(tc.input))
			if (err != nil) != tc.bad || string(got) != tc.want {
				t.Fatalf("got %q error %v", got, err)
			}
		})
	}
}

// workspaceTempDir keeps test fixtures inside the repository workspace.
func workspaceTempDir(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../../tmp")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp(root, "acp-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}
