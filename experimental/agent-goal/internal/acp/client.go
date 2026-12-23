// Package acp runs one ACP v1 stdio session per call.
package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Request describes one disposable session. Stdout and Stderr receive at most
// 1 MiB each of raw protocol frames and agent stderr, respectively.
// Diagnostics receives separately bounded client-generated messages.
// Instructions and Schema are trusted; Content is the user-turn context.
type Request struct {
	Command                                                          []string
	Workspace, Instructions, Schema, Content, Model, ReasoningEffort string
	Stdout, Stderr, Diagnostics                                      io.Writer
	BeforePrompt                                                     func() error
	OnTiming                                                         func(Timing)
}

// Result contains a single JSON object and whether the prompt may have reached
// the agent. A true PromptSent on failure means a worker may have changed files.
type Result struct {
	JSON       []byte
	PromptSent bool
}

// Timing records elapsed stage durations. Stage names indicate incomplete attempts.
type Timing struct {
	Stage                string        `json:"stage"`
	Complete             bool          `json:"complete"`
	LaunchInitialize     time.Duration `json:"launch_initialize_ns"`
	SessionCreation      time.Duration `json:"session_creation_ns"`
	SessionConfiguration time.Duration `json:"session_configuration_ns"`
	Prompt               time.Duration `json:"prompt_ns"`
	Processes            int           `json:"processes"`
	Sessions             int           `json:"sessions"`
}

const limit = 1 << 20
const permissionDiagnostic = "\nACP permission request cancelled; configure permissions in the agent\n"

type bounded struct {
	mu       sync.Mutex
	w        io.Writer
	n        int
	max      int
	exceeded bool
	err      error
}

func (b *bounded) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	remaining := b.max - b.n
	if n > remaining {
		b.exceeded = true
		p = p[:remaining]
	}
	if len(p) > 0 && b.w != nil && b.err == nil {
		var written int
		written, b.err = b.w.Write(p)
		if b.err == nil && written != len(p) {
			b.err = io.ErrShortWrite
		}
	}
	b.n += len(p)
	return n, nil
}

type frame struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
}
type option struct {
	ID       string   `json:"id"`
	Category string   `json:"category"`
	Type     string   `json:"type"`
	Current  string   `json:"currentValue"`
	Options  []choice `json:"options"`
}
type choice struct {
	Value   string   `json:"value"`
	Options []choice `json:"options"`
}

func values(cs []choice) []string {
	var out []string
	for _, c := range cs {
		if c.Value != "" {
			out = append(out, c.Value)
		}
		out = append(out, values(c.Options)...)
	}
	return out
}

// Run starts the configured command directly in Workspace and tears down its
// process group before returning. Context controls the entire attempt.
func Run(ctx context.Context, req Request) (res Result, err error) {
	timing := Timing{Stage: "launch_initialize"}
	stageStart := time.Now()
	advance := func(next string) {
		elapsed := time.Since(stageStart)
		switch timing.Stage {
		case "launch_initialize":
			timing.LaunchInitialize = elapsed
		case "session_creation":
			timing.SessionCreation = elapsed
		case "session_configuration":
			timing.SessionConfiguration = elapsed
		case "prompt":
			timing.Prompt = elapsed
		}
		timing.Stage = next
		stageStart = time.Now()
	}
	defer func() {
		if timing.Stage != "complete" {
			advance(timing.Stage)
		}
		if req.OnTiming != nil {
			req.OnTiming(timing)
		}
	}()
	if len(req.Command) == 0 || req.Command[0] == "" || !filepath.IsAbs(req.Workspace) {
		return res, errors.New("ACP requires a command and absolute workspace")
	}
	cmd := exec.Command(req.Command[0], req.Command[1:]...)
	cmd.Dir = req.Workspace
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, e := cmd.StdinPipe()
	if e != nil {
		return res, e
	}
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return res, e
	}
	stderr, e := cmd.StderrPipe()
	if e != nil {
		return res, e
	}
	if e = cmd.Start(); e != nil {
		return res, e
	}
	timing.Processes = 1
	outlog := &bounded{w: req.Stdout, max: limit}
	errlog := &bounded{w: req.Stderr, max: limit}
	diaglog := &bounded{w: req.Diagnostics, max: limit}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); _, _ = io.Copy(errlog, stderr) }()
	lines := make(chan []byte, 1)
	readerDone := make(chan struct{})
	readerStop := make(chan struct{})
	readErr := make(chan error, 1)
	go func() {
		defer close(readerDone)
		s := bufio.NewScanner(io.TeeReader(stdout, outlog))
		s.Buffer(make([]byte, 4096), limit+1)
		for s.Scan() {
			b := append([]byte(nil), s.Bytes()...)
			select {
			case lines <- b:
			case <-readerStop:
				return
			}
		}
		readErr <- s.Err()
		select {
		case lines <- nil:
		case <-readerStop:
		}
	}()
	defer func() {
		close(readerStop)
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = stdin.Close()
		_ = cmd.Wait()
		<-readerDone
		wg.Wait()
		if err == nil && (outlog.exceeded || errlog.exceeded || diaglog.exceeded) {
			err = errors.New("ACP diagnostic log exceeds limit")
		}
		if err == nil && (outlog.err != nil || errlog.err != nil || diaglog.err != nil) {
			err = fmt.Errorf("ACP log write failed: stdout %v, stderr %v, diagnostics %v", outlog.err, errlog.err, diaglog.err)
		}
	}()
	rawSend := func(v any) error {
		b, e := json.Marshal(v)
		if e != nil {
			return e
		}
		b = append(b, '\n')
		_, e = stdin.Write(b)
		return e
	}
	send := func(v any) error {
		done := make(chan error, 1)
		go func() { done <- rawSend(v) }()
		select {
		case e := <-done:
			return e
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	id := 0
	session := ""
	var text strings.Builder
	var opts []option
	permissionDeclined := false
	request := func(method string, params any, prompt bool) (json.RawMessage, error) { return nil, nil }
	_ = request
	request = func(method string, params any, prompt bool) (json.RawMessage, error) {
		id++
		current := id
		if prompt {
			if req.BeforePrompt != nil {
				if err := req.BeforePrompt(); err != nil {
					return nil, err
				}
			}
			res.PromptSent = true
		}
		if e := send(map[string]any{"jsonrpc": "2.0", "id": current, "method": method, "params": params}); e != nil {
			return nil, e
		}
		for {
			select {
			case <-ctx.Done():
				if prompt && session != "" {
					done := make(chan struct{})
					go func() {
						_ = rawSend(map[string]any{"jsonrpc": "2.0", "method": "session/cancel", "params": map[string]any{"sessionId": session}})
						close(done)
					}()
					select {
					case <-done:
						// Allow the agent a short opportunity to process cancellation.
						time.Sleep(50 * time.Millisecond)
					case <-time.After(100 * time.Millisecond):
					}
				}
				return nil, ctx.Err()
			case line := <-lines:
				if line == nil {
					e := <-readErr
					if e == nil {
						e = io.EOF
					}
					return nil, fmt.Errorf("ACP stream ended: %w", e)
				}
				var f frame
				if e := json.Unmarshal(line, &f); e != nil {
					return nil, fmt.Errorf("invalid ACP frame: %w", e)
				}
				if f.JSONRPC != "2.0" {
					return nil, errors.New("invalid ACP JSON-RPC version")
				}
				if f.Method != "" {
					if len(f.Result) > 0 || len(f.Error) > 0 {
						return nil, errors.New("invalid ACP request frame")
					}
					if len(f.Params) > 0 && f.Params[0] != '{' && f.Params[0] != '[' {
						return nil, errors.New("invalid ACP request params")
					}
					if len(f.ID) > 0 {
						var idValue any
						if json.Unmarshal(f.ID, &idValue) != nil {
							return nil, errors.New("invalid ACP request id")
						}
						switch idValue.(type) {
						case nil, string, float64:
						default:
							return nil, errors.New("invalid ACP request id")
						}
					}
				}
				if f.Method != "" && len(f.ID) > 0 {
					var reply any
					if f.Method == "session/request_permission" {
						permissionDeclined = true
						reply = map[string]any{"jsonrpc": "2.0", "id": f.ID, "result": map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}}
						_, _ = io.WriteString(diaglog, permissionDiagnostic)
					} else {
						reply = map[string]any{"jsonrpc": "2.0", "id": f.ID, "error": map[string]any{"code": -32601, "message": "client method unavailable"}}
					}
					if e := send(reply); e != nil {
						return nil, e
					}
					continue
				}
				if f.Method == "session/update" {
					var p struct {
						Session string `json:"sessionId"`
						Update  struct {
							Kind    string          `json:"sessionUpdate"`
							Content json.RawMessage `json:"content"`
							Options json.RawMessage `json:"configOptions"`
						} `json:"update"`
					}
					if e := json.Unmarshal(f.Params, &p); e != nil {
						return nil, e
					}
					if p.Session == "" || p.Update.Kind == "" {
						return nil, errors.New("invalid ACP session update")
					}
					if p.Session == session {
						if p.Update.Kind == "config_option_update" {
							if e := json.Unmarshal(p.Update.Options, &opts); e != nil {
								return nil, fmt.Errorf("invalid ACP config options: %w", e)
							}
						}
						if prompt && p.Update.Kind == "agent_message_chunk" {
							var content struct {
								Type string `json:"type"`
								Text string `json:"text"`
							}
							if e := json.Unmarshal(p.Update.Content, &content); e != nil {
								return nil, fmt.Errorf("invalid ACP agent message: %w", e)
							}
							if content.Type != "text" {
								continue
							}
							if text.Len()+len(content.Text) > limit {
								return nil, errors.New("ACP result exceeds limit")
							}
							text.WriteString(content.Text)
						}
					}
					continue
				}
				if f.Method != "" {
					continue
				}
				if len(f.Result) > 0 && len(f.Error) > 0 {
					return nil, errors.New("invalid ACP response frame")
				}
				var got int
				if json.Unmarshal(f.ID, &got) != nil || got != current {
					return nil, errors.New("unexpected ACP response id")
				}
				if len(f.Error) > 0 && string(f.Error) != "null" {
					return nil, fmt.Errorf("ACP %s: %s", method, f.Error)
				}
				if len(f.Result) == 0 {
					return nil, errors.New("missing ACP result")
				}
				return f.Result, nil
			}
		}
	}
	initRaw, e := request("initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}, false)
	if e != nil {
		return res, e
	}
	var init struct {
		Version      int `json:"protocolVersion"`
		Capabilities struct {
			Session struct {
				SystemPrompt json.RawMessage `json:"systemPrompt"`
			} `json:"sessionCapabilities"`
		} `json:"agentCapabilities"`
	}
	if e = json.Unmarshal(initRaw, &init); e != nil {
		return res, e
	}
	if init.Version != 1 {
		return res, fmt.Errorf("unsupported ACP version %d", init.Version)
	}
	advance("session_creation")
	instructions := req.Instructions + "\n\nReturn exactly one JSON object matching this schema, without Markdown:\n" + req.Schema
	supports := len(init.Capabilities.Session.SystemPrompt) > 0 && string(init.Capabilities.Session.SystemPrompt) != "null" && string(init.Capabilities.Session.SystemPrompt) != "false"
	newParams := map[string]any{"cwd": req.Workspace, "mcpServers": []any{}}
	if supports {
		newParams["systemPrompt"] = map[string]any{"mode": "append", "content": []any{map[string]any{"type": "text", "text": instructions}}}
	}
	raw, e := request("session/new", newParams, false)
	if e != nil {
		return res, e
	}
	var setup struct {
		Session string   `json:"sessionId"`
		Options []option `json:"configOptions"`
	}
	if e = json.Unmarshal(raw, &setup); e != nil {
		return res, e
	}
	session = setup.Session
	opts = setup.Options
	if session == "" {
		return res, errors.New("ACP session missing ID")
	}
	timing.Sessions = 1
	advance("session_configuration")
	for _, setting := range []struct{ category, value string }{{"model", req.Model}, {"thought_level", req.ReasoningEffort}} {
		if setting.value == "" {
			continue
		}
		found := false
		var available []string
		var selected option
		for _, o := range opts {
			if o.Category == setting.category && o.Type == "select" {
				vs := values(o.Options)
				available = append(available, vs...)
				if !found {
					for _, v := range vs {
						if v == setting.value {
							found = true
							selected = o
							break
						}
					}
				}
			}
		}
		if !found {
			return res, fmt.Errorf("ACP %s %q unavailable; choices: %s", setting.category, setting.value, strings.Join(available, ", "))
		}
		raw, e = request("session/set_config_option", map[string]any{"sessionId": session, "configId": selected.ID, "value": setting.value}, false)
		if e != nil {
			return res, e
		}
		var updated struct {
			Options []option `json:"configOptions"`
		}
		if e = json.Unmarshal(raw, &updated); e != nil {
			return res, e
		}
		opts = updated.Options
		applied := false
		for _, o := range opts {
			if o.ID == selected.ID && o.Current == setting.value {
				applied = true
			}
		}
		if !applied {
			return res, fmt.Errorf("ACP %s %q was not applied", setting.category, setting.value)
		}
	}
	content := req.Content
	if !supports {
		content = instructions + "\n\n" + content
	}
	advance("prompt")
	raw, e = request("session/prompt", map[string]any{"sessionId": session, "prompt": []any{map[string]any{"type": "text", "text": content}}}, true)
	if e != nil {
		return res, e
	}
	advance("complete")
	timing.Complete = true
	var stop struct {
		Reason string `json:"stopReason"`
	}
	if e = json.Unmarshal(raw, &stop); e != nil {
		return res, e
	}
	if stop.Reason == "cancelled" && permissionDeclined {
		return res, errors.New("ACP turn stopped: cancelled after a permission request was declined")
	}
	if stop.Reason != "end_turn" {
		return res, fmt.Errorf("ACP turn stopped: %s", stop.Reason)
	}
	data, e := extractResult([]byte(text.String()))
	if e != nil {
		return res, e
	}
	res.JSON = data
	return res, nil
}

// extractResult permits prose before one final object but fails closed on
// malformed, multiple, or trailing content. A single JSON fence is supported.
func extractResult(input []byte) ([]byte, error) {
	data := bytes.TrimSpace(input)
	fail := func() ([]byte, error) {
		return nil, errors.New("ACP response does not contain one unambiguous final JSON object")
	}
	if bytes.HasSuffix(data, []byte("```")) {
		data = bytes.TrimSpace(data[:len(data)-3])
		i := bytes.LastIndex(data, []byte("```"))
		if i < 0 {
			return fail()
		}
		marker := bytes.TrimSpace(data[i+3:])
		if !bytes.HasPrefix(marker, []byte("{")) {
			newline := bytes.IndexByte(marker, '\n')
			if newline < 0 || !bytes.Equal(bytes.TrimSpace(marker[:newline]), []byte("json")) {
				return fail()
			}
			data = append(append([]byte(nil), data[:i]...), marker[newline+1:]...)
		} else {
			data = append(append([]byte(nil), data[:i]...), marker...)
		}
	}
	var result []byte
	for pos := 0; pos < len(data); {
		i := bytes.IndexByte(data[pos:], '{')
		if i < 0 {
			break
		}
		i += pos
		dec := json.NewDecoder(bytes.NewReader(data[i:]))
		var raw json.RawMessage
		if dec.Decode(&raw) != nil {
			return fail()
		}
		if len(raw) == 0 || raw[0] != '{' || result != nil {
			return fail()
		}
		result = append([]byte(nil), raw...)
		pos = i + int(dec.InputOffset())
		if len(bytes.TrimSpace(data[pos:])) != 0 {
			return fail()
		}
	}
	if result == nil {
		return fail()
	}
	return result, nil
}
