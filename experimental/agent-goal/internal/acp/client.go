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
	Command                                                                []string
	Workspace, Instructions, Schema, Content, Model, ReasoningEffort, Mode string
	Stdout, Stderr, Diagnostics                                            io.Writer
	BeforePrompt                                                           func() error
	OnTiming                                                               func(Timing)
	OnLauncherStart                                                        func()
	OnLauncherReady                                                        func(time.Duration)
	OnSessionOpen                                                          func()
	OnSessionReady                                                         func(time.Duration)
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
	SessionClose         time.Duration `json:"session_close_ns"`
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

func hasChoice(cs []choice, value string) bool {
	for _, c := range cs {
		if c.Value == value || hasChoice(c.Options, value) {
			return true
		}
	}
	return false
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

type rpcError struct {
	method string
	raw    json.RawMessage
}

func (e *rpcError) Error() string { return fmt.Sprintf("ACP %s: %s", e.method, e.raw) }
func (e *rpcError) unavailable() bool {
	var v struct {
		Code int `json:"code"`
	}
	return json.Unmarshal(e.raw, &v) == nil && v.Code == -32601
}

// Connection owns one launcher. Attempts must be serial. A connection is
// invalidated after any failed attempt and after two sessions: this conservative
// fallback bounds retained sessions where session close is not advertised.
type Connection struct {
	mu                            sync.Mutex
	stdin                         io.WriteCloser
	lines                         chan []byte
	readErr                       chan error
	closeTransport                func() error
	errlog                        *bounded
	id, sessions                  int
	initialized, supports, closed bool
	closeSupported                bool
	openDuration                  time.Duration
	seen                          map[string]bool
}

// Open starts a launcher; initialize is charged to the first attempt.
// Stderr is process-wide. Shared Run calls log attributable frames to their own Stdout.
func Open(req Request) (*Connection, error) {
	started := time.Now()
	if len(req.Command) == 0 || req.Command[0] == "" || !filepath.IsAbs(req.Workspace) {
		return nil, errors.New("ACP requires a command and absolute workspace")
	}
	cmd := exec.Command(req.Command[0], req.Command[1:]...)
	cmd.Dir = req.Workspace
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	stdout, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	stderr, e := cmd.StderrPipe()
	if e != nil {
		return nil, e
	}
	if req.OnLauncherStart != nil {
		req.OnLauncherStart()
	}
	if e = cmd.Start(); e != nil {
		return nil, e
	}

	errlog := &bounded{w: req.Stderr, max: limit}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); _, _ = io.Copy(errlog, stderr) }()
	lines := make(chan []byte, 1)
	readerDone := make(chan struct{})
	readerStop := make(chan struct{})
	readErr := make(chan error, 1)
	go func() {
		defer close(readerDone)
		s := bufio.NewScanner(stdout)
		s.Split(func(data []byte, atEOF bool) (int, []byte, error) {
			if i := bytes.IndexByte(data, '\n'); i >= 0 {
				return i + 1, data[:i+1], nil
			}
			if atEOF && len(data) > 0 {
				return len(data), data, nil
			}
			return 0, nil, nil
		})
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
	closeTransport := func() error {
		// Drain while stopping the process so a full frame queue cannot block the reader.
		var drainErr error
		drained := make(chan struct{})
		go func() {
			defer close(drained)
			for {
				select {
				case line := <-lines:
					if line != nil {
						drainErr = errors.New("unexpected ACP output during connection close")
					}
				case <-readerDone:
					for {
						select {
						case line := <-lines:
							if line != nil {
								drainErr = errors.New("unexpected ACP output during connection close")
							}
						default:
							return
						}
					}
				}
			}
		}()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = stdin.Close()
		// Let pipe readers consume bytes already written before Wait closes its pipes.
		stderrDone := make(chan struct{})
		go func() { wg.Wait(); close(stderrDone) }()
		pipesDone := make(chan struct{})
		go func() { <-drained; <-stderrDone; close(pipesDone) }()
		timedOut := false
		select {
		case <-pipesDone:
		case <-time.After(250 * time.Millisecond):
			timedOut = true
		}
		_ = cmd.Wait()
		<-pipesDone
		if timedOut {
			drainErr = errors.Join(drainErr, errors.New("ACP pipe drain timed out; output may be incomplete"))
		}
		close(readerStop)
		errlog.mu.Lock()
		defer errlog.mu.Unlock()
		if errlog.exceeded {
			drainErr = errors.Join(drainErr, errors.New("ACP diagnostic log exceeds limit"))
		}
		if errlog.err != nil {
			drainErr = errors.Join(drainErr, errors.New("ACP log write failed"))
		}
		select {
		case e := <-readErr:
			if e != nil {
				drainErr = errors.Join(drainErr, fmt.Errorf("ACP stream read: %w", e))
			}
		default:
		}
		return drainErr
	}
	return &Connection{stdin: stdin, lines: lines, readErr: readErr, closeTransport: closeTransport, errlog: errlog, openDuration: time.Since(started)}, nil
}

// Available reports whether a fresh session can be started on this connection.
func (c *Connection) Available() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.closed && (c.closeSupported || c.sessions < 2)
}

// Close stops the launcher and releases its process group.
func (c *Connection) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		return c.closeTransport()
	}
	return nil
}

// Run executes one fresh session. Any error makes the connection unusable.
func (c *Connection) Run(ctx context.Context, req Request) (res Result, err error) {
	started := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || (!c.closeSupported && c.sessions >= 2) {
		return res, errors.New("ACP connection unusable or session limit reached")
	}
	defer func() {
		if err != nil && !c.closed {
			c.closed = true
			_ = c.closeTransport()
		}
	}()
	stdin, lines, readErr := c.stdin, c.lines, c.readErr
	outlog, errlog := &bounded{w: req.Stdout, max: limit}, c.errlog
	diaglog := &bounded{w: req.Diagnostics, max: limit}
	defer func() {
		if err != nil {
			c.closed = true
			closeErr := c.closeTransport()
			err = errors.Join(err, closeErr)
		}
		outlog.mu.Lock()
		defer outlog.mu.Unlock()
		errlog.mu.Lock()
		defer errlog.mu.Unlock()
		if err == nil && (outlog.exceeded || errlog.exceeded || diaglog.exceeded) {
			err = errors.New("ACP diagnostic log exceeds limit")
		}
		if err == nil && (outlog.err != nil || errlog.err != nil || diaglog.err != nil) {
			err = errors.New("ACP log write failed")
		}
	}()
	timing := Timing{Stage: "launch_initialize"}
	stageStart := started
	advance := func(next string) {
		elapsed := time.Since(stageStart)
		switch timing.Stage {
		case "launch_initialize":
			timing.LaunchInitialize = elapsed
			timing.LaunchInitialize += c.openDuration
			c.openDuration = 0
		case "session_creation":
			timing.SessionCreation = elapsed
		case "session_configuration":
			timing.SessionConfiguration = elapsed
		case "prompt":
			timing.Prompt = elapsed
		case "session_close":
			timing.SessionClose = elapsed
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
	if !c.initialized {
		timing.Processes = 1
	}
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

	id := c.id
	session := ""
	var text strings.Builder
	var opts []option
	permissionDeclined := false
	request := func(method string, params any, prompt bool) (json.RawMessage, error) { return nil, nil }
	_ = request
	request = func(method string, params any, prompt bool) (json.RawMessage, error) {
		id++
		c.id = id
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
				// Responses belong to the outstanding request. Session-bearing messages
				// belong only to the active session; untagged messages are isolated.
				if f.Method == "" {
					var responseID int
					if json.Unmarshal(f.ID, &responseID) != nil || responseID != current {
						return nil, errors.New("unexpected ACP response id")
					}
					_, _ = outlog.Write(line)
				} else {
					var tag struct {
						Session string `json:"sessionId"`
					}
					if len(f.Params) > 0 {
						_ = json.Unmarshal(f.Params, &tag)
					}
					if tag.Session != "" {
						if tag.Session != session {
							return nil, errors.New("ACP frame for inactive session")
						}
						_, _ = outlog.Write(line)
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
					if p.Session != session && c.seen[p.Session] {
						return nil, errors.New("ACP update for inactive session")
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
					return nil, &rpcError{method: method, raw: f.Error}
				}
				if len(f.Result) == 0 {
					return nil, errors.New("missing ACP result")
				}
				return f.Result, nil
			}
		}
	}
	if !c.initialized {
		initRaw, e := request("initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}, false)
		if e != nil {
			return res, e
		}
		var init struct {
			Version      int `json:"protocolVersion"`
			Capabilities struct {
				Session struct {
					SystemPrompt json.RawMessage `json:"systemPrompt"`
					Close        json.RawMessage `json:"close"`
				} `json:"sessionCapabilities"`
			} `json:"agentCapabilities"`
		}
		if e = json.Unmarshal(initRaw, &init); e != nil {
			return res, e
		}
		if init.Version != 1 {
			return res, fmt.Errorf("unsupported ACP version %d", init.Version)
		}
		c.supports = len(init.Capabilities.Session.SystemPrompt) > 0 && string(init.Capabilities.Session.SystemPrompt) != "null" && string(init.Capabilities.Session.SystemPrompt) != "false"
		c.closeSupported = len(init.Capabilities.Session.Close) > 0 && string(init.Capabilities.Session.Close) != "null" && string(init.Capabilities.Session.Close) != "false"
		c.initialized = true
		if req.OnLauncherReady != nil {
			req.OnLauncherReady(time.Since(stageStart) + c.openDuration)
		}
	}
	advance("session_creation")
	if req.OnSessionOpen != nil {
		req.OnSessionOpen()
	}
	instructions := req.Instructions + "\n\nReturn exactly one JSON object matching this schema, without Markdown:\n" + req.Schema
	supports := c.supports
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
	if c.seen[session] {
		return res, errors.New("ACP reused session ID")
	}
	if c.seen == nil {
		c.seen = make(map[string]bool)
	}
	c.seen[session] = true
	timing.Sessions = 1
	c.sessions++
	advance("session_configuration")
	type setting struct{ category, value string }
	modelSettings := []setting{{"model", req.Model}, {"thought_level", req.ReasoningEffort}}
	modeSetting := setting{"mode", req.Mode}
	offers := func(o option, s setting) bool {
		return o.Category == s.category && o.Type == "select" && hasChoice(o.Options, s.value)
	}
	apply := func(s setting, deferUnavailable bool) error {
		if s.value == "" {
			return nil
		}
		for _, o := range opts {
			if !offers(o, s) {
				continue
			}
			raw, err := request("session/set_config_option", map[string]any{"sessionId": session, "configId": o.ID, "value": s.value}, false)
			if err != nil {
				return err
			}
			var updated struct {
				Options []option `json:"configOptions"`
			}
			if err = json.Unmarshal(raw, &updated); err != nil {
				return err
			}
			opts = updated.Options
			for _, applied := range opts {
				if applied.ID == o.ID && applied.Current == s.value && offers(applied, s) {
					return nil
				}
			}
			return fmt.Errorf("ACP %s %q was not applied", s.category, s.value)
		}
		if deferUnavailable {
			return nil
		}
		var available []string
		for _, o := range opts {
			if o.Category == s.category && o.Type == "select" {
				available = append(available, values(o.Options)...)
			}
		}
		return fmt.Errorf("ACP %s %q unavailable; choices: %s", s.category, s.value, strings.Join(available, ", "))
	}
	effective := func(s setting) bool {
		if s.value == "" {
			return true
		}
		for _, o := range opts {
			if o.Current == s.value && offers(o, s) {
				return true
			}
		}
		return false
	}
	// A configured mode may expose missing choices. Defer only failed lookups;
	// an attempted setter must succeed before any further settings are changed.
	for _, s := range modelSettings {
		if e = apply(s, modeSetting.value != ""); e != nil {
			return res, e
		}
	}
	if e = apply(modeSetting, false); e != nil {
		return res, e
	}
	// Use the refreshed options to apply missing or displaced values once,
	// in dependency order, without setting the mode again.
	for _, s := range modelSettings {
		if !effective(s) {
			if e = apply(s, false); e != nil {
				return res, e
			}
		}
	}
	for _, s := range modelSettings {
		if !effective(s) {
			return res, fmt.Errorf("ACP %s %q is not effective", s.category, s.value)
		}
	}
	if !effective(modeSetting) {
		return res, fmt.Errorf("ACP mode %q is not effective", modeSetting.value)
	}

	if req.OnSessionReady != nil {
		req.OnSessionReady(timing.SessionCreation + time.Since(stageStart))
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
	advance("session_close")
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
	if c.closeSupported {
		_, e = request("session/close", map[string]any{"sessionId": session}, false)
		if e != nil {
			var rpc *rpcError
			if errors.As(e, &rpc) && rpc.unavailable() {
				c.closeSupported = false
			} else {
				return res, e
			}
		}
	}
	advance("complete")
	timing.Complete = true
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
