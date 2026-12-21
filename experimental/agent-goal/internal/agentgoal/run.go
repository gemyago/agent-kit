package agentgoal

import (
	"bytes"
	"context"

	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/gemyago/agent-kit/experimental/agent-goal/internal/acp"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

func workspace(p string) (string, error) {
	if p != "" {
		return filepath.Abs(p)
	}
	d, e := os.Getwd()
	if e != nil {
		return "", e
	}
	c := exec.Command("git", "rev-parse", "--show-toplevel")
	c.Dir = d
	b, e := c.Output()
	if e == nil {
		return strings.TrimSpace(string(b)), nil
	}
	return d, nil
}
func atomic(path string, b []byte) error {
	dir := filepath.Dir(path)
	stageDir := dir
	if parts := strings.SplitN(path, string(os.PathSeparator)+".agent-goal"+string(os.PathSeparator), 2); len(parts) == 2 {
		stageDir = filepath.Join(parts[0], "tmp")
	}
	if e := os.MkdirAll(stageDir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(stageDir, "agent-goal-state-")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	if ce := f.Close(); e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if e = os.Rename(name, path); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func save(path string, s *goalState) error {
	b, e := json.MarshalIndent(s, "", "  ")
	if e != nil {
		return e
	}
	return atomic(path, append(b, '\n'))
}
func load(path string) (*goalState, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var s goalState
	if e = json.Unmarshal(b, &s); e != nil {
		return nil, e
	}
	if s.Version != 1 {
		return nil, fmt.Errorf("unsupported state schema in %s", path)
	}
	return &s, nil
}
func initStore(root string) (string, error) {
	p := filepath.Join(root, ".agent-goal")
	if e := os.MkdirAll(p, 0700); e != nil {
		return "", e
	}
	ig := filepath.Join(p, ".gitignore")
	b, e := os.ReadFile(ig)
	if e != nil && !os.IsNotExist(e) {
		return "", e
	}
	if strings.TrimSpace(string(b)) != "*" && !strings.HasSuffix(strings.TrimSpace(string(b)), "\n*") {
		if len(b) > 0 && b[len(b)-1] != '\n' {
			b = append(b, '\n')
		}
		b = append(b, []byte("*\n")...)
		if e = atomic(ig, b); e != nil {
			return "", e
		}
	}
	return p, nil
}

//go:embed prompts/*.md
var prompts embed.FS

var roleInstructions = loadPrompts()

func loadPrompts() map[string]string {
	result := make(map[string]string)
	for _, role := range []string{"planner", "worker", "guard"} {
		b, err := prompts.ReadFile("prompts/" + role + ".md")
		if err != nil {
			panic(err)
		}
		result[role] = strings.TrimSpace(string(b))
	}
	return result
}

var validID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

// Run executes a CLI command.
func Run(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: agent-goal register|run|status|journal ID [options]")
	}
	op, id := args[0], args[1]
	if !validID.MatchString(id) {
		return errors.New("invalid goal ID")
	}
	fs := flag.NewFlagSet(op, flag.ContinueOnError)
	ws := fs.String("workspace", "", "workspace")
	rounds := fs.Int("rounds", 5, "round limit")
	note := fs.String("note", "", "operator note")
	reconcile := fs.String("reconcile", "", "worker reconciliation")
	rest := args[2:]
	goalFile := ""
	if op == "register" && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		goalFile = rest[0]
		rest = rest[1:]
	}
	if e := fs.Parse(rest); e != nil {
		return e
	}
	root, e := workspace(*ws)
	if e != nil {
		return e
	}
	store := filepath.Join(root, ".agent-goal")
	dir := filepath.Join(store, id)
	statePath := filepath.Join(dir, "state.json")
	if op == "register" {
		if goalFile == "" {
			return errors.New("goal file required")
		}
		b, e := os.ReadFile(goalFile)
		if e != nil {
			return e
		}
		if strings.TrimSpace(string(b)) == "" {
			return errors.New("empty goal")
		}
		if !validUTF8(b) {
			return errors.New("goal must be UTF-8")
		}
		store, e = initStore(root)
		if e != nil {
			return e
		}
		if _, e = os.Stat(dir); e == nil {
			return errors.New("goal already exists")
		} else if !os.IsNotExist(e) {
			return e
		}
		stageDir := filepath.Join(root, "tmp")
		if e = os.MkdirAll(stageDir, 0700); e != nil {
			return e
		}
		staging, e := os.MkdirTemp(stageDir, "agent-goal-register-")
		if e != nil {
			return e
		}
		defer os.RemoveAll(staging)
		if e = os.WriteFile(filepath.Join(staging, "goal.md"), b, 0600); e != nil {
			return e
		}
		s := goalState{Version: 1, ID: id, Status: "registered", Phase: "planner", Round: 1, Attempt: 1, Journal: []journalEntry{}}
		if e = save(filepath.Join(staging, "state.json"), &s); e != nil {
			return e
		}
		return os.Rename(staging, dir)
	}
	s, e := load(statePath)
	if e != nil {
		return fmt.Errorf("%s: %w", statePath, e)
	}
	if op == "status" {
		fmt.Printf("%s: %s, phase %s", id, s.Status, s.Phase)
		if s.InFlight != nil {
			fmt.Print(" (interrupted or in flight)")
		}
		if s.Reason != "" {
			fmt.Printf("; %s", s.Reason)
		}
		fmt.Println()
		return nil
	}
	if op == "journal" {
		for _, j := range s.Journal {
			fmt.Printf("%04d/%02d %s %s: %s %s\n", j.Round, j.Attempt, j.Role, j.Outcome, j.Summary, strings.Join(j.References, " "))
		}
		return nil
	}
	if op != "run" {
		return errors.New("unknown command")
	}
	if *rounds < 1 {
		return errors.New("rounds must be positive")
	}
	lock, e := os.OpenFile(filepath.Join(store, "run.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return errors.New("workspace is locked")
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	// Re-read after acquiring the workspace lock.
	s, e = load(statePath)
	if e != nil {
		return e
	}
	entries, e := os.ReadDir(store)
	if e != nil {
		return e
	}
	for _, ent := range entries {
		if !ent.IsDir() || ent.Name() == id || strings.HasPrefix(ent.Name(), ".") {
			continue
		}
		other, er := load(filepath.Join(store, ent.Name(), "state.json"))
		if er != nil {
			return er
		}
		if other.Reconcile || (other.InFlight != nil && other.InFlight.Role == "worker" && !other.InFlight.PrePrompt) {
			return fmt.Errorf("goal %s needs worker reconciliation", ent.Name())
		}
	}
	if s.Status == "complete" {
		fmt.Println("complete")
		return nil
	}
	if s.InFlight != nil {
		if s.InFlight.Role == "worker" && !s.InFlight.PrePrompt {
			s.Reconcile = true
		}
		s.InFlight = nil
	}
	if s.Reconcile {
		if strings.TrimSpace(*reconcile) == "" {
			s.Status = "paused"
			s.Reason = "worker requires reconciliation"
			if e = save(statePath, s); e != nil {
				return e
			}
			return errors.New(s.Reason)
		}
		s.Reconcile = false
		s.Phase = "planner"
		s.Findings = json.RawMessage(mustJSON(map[string]string{"reconciliation": *reconcile}))
		s.Journal = append(s.Journal, entry(s, "operator", "reconciled", *reconcile, nil))
	} else if *reconcile != "" {
		return errors.New("no worker needs reconciliation")
	}
	if *note != "" {
		s.Journal = append(s.Journal, entry(s, "operator", "note", *note, nil))
		s.Findings = json.RawMessage(mustJSON(map[string]string{"note": *note}))
	}
	if s.Phase == "paused" {
		s.Phase = "planner"
	}
	b, e := os.ReadFile(filepath.Join(root, "agent-goal.json"))
	if e != nil {
		return e
	}
	var cfg config
	if e = json.Unmarshal(b, &cfg); e != nil {
		return e
	}
	for _, c := range []*roleConfig{&cfg.Planner, &cfg.Worker, &cfg.Guard} {
		if c.Timeout < 0 {
			return errors.New("invalid role configuration")
		}
		if c.Adapter == "codex" {
			if c.Adapter != "codex" || len(c.Command) != 0 || strings.TrimSpace(c.Model) == "" {
				return errors.New("invalid adapter configuration: expected codex with model and no command")
			}
			switch c.ReasoningEffort {
			case "", "none", "minimal", "low", "medium", "high", "xhigh":
			default:
				return fmt.Errorf("unsupported reasoning effort %q", c.ReasoningEffort)
			}
			path, err := exec.LookPath("codex")
			if err != nil {
				return fmt.Errorf("codex executable: %w", err)
			}
			c.Command = []string{path}
			continue
		}
		if len(c.Command) == 0 || (c.Adapter != "acp" && (c.Adapter != "" || c.Model != "" || c.ReasoningEffort != "")) {
			return errors.New("invalid command configuration")
		}
		if strings.Contains(c.Command[0], "/") && !filepath.IsAbs(c.Command[0]) {
			c.Command[0] = filepath.Join(root, c.Command[0])
		}
		path, err := exec.LookPath(c.Command[0])
		if err != nil {
			return fmt.Errorf("invalid command %q: %w", c.Command[0], err)
		}
		c.Command[0] = path
	}
	goal, e := os.ReadFile(filepath.Join(dir, "goal.md"))
	if e != nil {
		return e
	}
	s.Status = "running"
	s.Reason = ""
	if e = save(statePath, s); e != nil {
		return e
	}
	startRound := s.Round
	started := 0
	for {
		if s.Phase == "planner" {
			if started >= *rounds {
				s.Status = "paused"
				s.Reason = "round limit reached"
				return save(statePath, s)
			}
			if s.Round > startRound || s.Attempt == 1 {
				started++
			}
		}
		role := s.Phase
		mode := ""
		if strings.HasPrefix(role, "guard-") {
			mode = strings.TrimPrefix(role, "guard-")
			role = "guard"
		}
		c := cfg.Planner
		if role == "worker" {
			c = cfg.Worker
		}
		if role == "guard" {
			c = cfg.Guard
		}
		rd := filepath.Join(dir, "rounds", fmt.Sprintf("%04d", s.Round))
		if e = os.MkdirAll(rd, 0700); e != nil {
			return e
		}
		prefix := fmt.Sprintf("%02d-%s-", s.Attempt, role)
		flight := &inFlight{Role: role, Round: s.Round, Attempt: s.Attempt, Prefix: filepath.Join(rd, prefix), PrePrompt: c.Adapter == "acp"}
		s.InFlight = flight
		s.Attempt++
		if e = save(statePath, s); e != nil {
			return e
		}
		req := map[string]interface{}{"instructions": roleInstructions[role], "version": 1, "role": role, "goal_id": id, "goal": string(goal), "workspace": root, "round": flight.Round, "attempt": flight.Attempt, "round_directory": rd, "attempt_prefix": flight.Prefix, "journal_path": statePath, "journal": s.Journal, "assignment": s.Assignment, "report": s.Report, "findings": s.Findings, "mode": mode}
		rb := mustJSON(req)
		if e = os.WriteFile(flight.Prefix+"request.json", rb, 0600); e != nil {
			return e
		}
		out, raw, stderr, startedCmd, callErr := invokeAttempt(root, c, rb, flight.Prefix, func() error {
			flight.PrePrompt = false
			return save(statePath, s)
		})
		if c.Adapter != "acp" {
			if e = os.WriteFile(flight.Prefix+"stdout.log", raw, 0600); e != nil {
				return e
			}
			if e = os.WriteFile(flight.Prefix+"stderr.log", stderr, 0600); e != nil {
				return e
			}
		}
		if callErr != nil && c.Adapter == "codex" {
			effort := c.ReasoningEffort
			if effort == "" {
				effort = "default"
			}
			callErr = fmt.Errorf("codex model %q reasoning effort %q failed: %w; stderr: %s", c.Model, effort, callErr, flight.Prefix+"stderr.log")
		}
		var result roleResult
		if callErr == nil {
			callErr = json.Unmarshal(out, &result)
		}
		if callErr == nil {
			callErr = validate(root, role, result)
		}
		if callErr != nil {
			s.InFlight = nil
			s.Status = "paused"
			s.Reason = callErr.Error()
			if role == "worker" && startedCmd {
				s.Reconcile = true
				s.Reason = "worker requires reconciliation: " + s.Reason
			}
			refs := []string{flight.Prefix + "stdout.log", flight.Prefix + "stderr.log"}
			if c.Adapter == "acp" {
				refs = append(refs, flight.Prefix+"diagnostics.log")
			}
			s.Journal = append(s.Journal, entryFlight(flight, "failed", s.Reason, refs))
			if e = save(statePath, s); e != nil {
				return e
			}
			return errors.New(s.Reason)
		}
		if e = atomic(flight.Prefix+"result.json", out); e != nil {
			return e
		}
		refs := []string{flight.Prefix + "result.json", flight.Prefix + "stdout.log", flight.Prefix + "stderr.log"}
		if c.Adapter == "acp" {
			refs = append(refs, flight.Prefix+"diagnostics.log")
		}
		for i, artifact := range result.Artifacts {
			data, missing, err := readArtifact(root, artifact, role == "guard" && result.Outcome == "needs_work")
			if err != nil {
				return fmt.Errorf("copy artifact %s: %w", artifact, err)
			}
			if missing {
				continue
			}
			copyPath := fmt.Sprintf("%sevidence-%02d.txt", flight.Prefix, i+1)
			if err = atomic(copyPath, data); err != nil {
				return err
			}
			refs = append(refs, copyPath)
		}
		s.InFlight = nil
		s.Journal = append(s.Journal, entryFlight(flight, result.Outcome, result.Summary, refs))
		fmt.Printf("%s: %s - %s (%s)\n", role, result.Outcome, result.Summary, flight.Prefix)
		switch role {
		case "planner":
			switch result.Outcome {
			case "work":
				s.Assignment = result.Assignment
				s.Phase = "worker"
			case "complete":
				s.Findings = out
				s.Phase = "guard-final"
			case "blocked":
				s.Phase = "paused"
				s.Status = "paused"
				s.Reason = result.Reason
			}
		case "worker":
			s.Report = out
			s.Phase = "guard-assignment"
		case "guard":
			s.Findings = out
			if result.Outcome == "blocked" {
				s.Phase = "paused"
				s.Status = "paused"
				s.Reason = result.Reason
			} else if mode == "final" && result.Outcome == "verified" {
				s.Status = "complete"
				s.Phase = "complete"
			} else {
				s.Round++
				s.Attempt = 1
				s.Phase = "planner"
			}
		}
		if e = save(statePath, s); e != nil {
			return e
		}
		if s.Status != "running" {
			return nil
		}
	}
}
func mustJSON(v interface{}) []byte {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}
func validUTF8(b []byte) bool { return utf8.Valid(b) }
func entry(s *goalState, role, outcome, summary string, refs []string) journalEntry {
	return journalEntry{s.Round, s.Attempt, role, time.Now().UTC().Format(time.RFC3339), outcome, strings.ReplaceAll(summary, "\n", " "), refs}
}
func entryFlight(f *inFlight, outcome, summary string, refs []string) journalEntry {
	return journalEntry{f.Round, f.Attempt, f.Role, time.Now().UTC().Format(time.RFC3339), outcome, strings.ReplaceAll(summary, "\n", " "), refs}
}

var roleOutcomes = map[string][]string{
	"planner": {"work", "complete", "blocked"},
	"worker":  {"reported"},
	"guard":   {"verified", "needs_work", "blocked"},
}

func outputSchema(role string) ([]byte, error) {
	outcomes, ok := roleOutcomes[role]
	if !ok {
		return nil, fmt.Errorf("unknown role %q", role)
	}
	properties := map[string]interface{}{
		"outcome":    map[string]interface{}{"type": "string", "enum": outcomes},
		"summary":    map[string]interface{}{"type": "string", "description": "Nonblank summary of the result."},
		"assignment": map[string]interface{}{"type": "string", "description": "For planner work, describe task, scope and acceptance criteria; otherwise empty."},
		"evidence":   map[string]interface{}{"type": "string", "description": "For planner completion or final guard review, enumerate every criterion and milestone in the full goal with concrete observations; for assignment guard review, describe observations for that assignment; otherwise empty."},
		"reason":     map[string]interface{}{"type": "string", "description": "For blocked, explain why; otherwise empty."},
		"artifacts":  map[string]interface{}{"type": "array", "items": map[string]string{"type": "string"}, "description": "Existing workspace file paths supporting the result, or an empty array."},
	}
	return json.Marshal(map[string]interface{}{"type": "object", "properties": properties, "required": []string{"outcome", "summary", "assignment", "evidence", "reason", "artifacts"}, "additionalProperties": false})
}

func invoke(root string, c roleConfig, input []byte) ([]byte, []byte, bool, error) {
	out, _, stderr, sent, err := invokeAttempt(root, c, input, "", nil)
	return out, stderr, sent, err
}

func invokeAttempt(root string, c roleConfig, input []byte, prefix string, beforePrompt func() error) ([]byte, []byte, []byte, bool, error) {
	if c.Adapter == "acp" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if c.Timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, time.Duration(c.Timeout)*time.Second)
			defer cancel()
		}
		var req struct {
			Role string `json:"role"`
		}
		if err := json.Unmarshal(input, &req); err != nil {
			return nil, nil, nil, false, err
		}
		schema, err := outputSchema(req.Role)
		if err != nil {
			return nil, nil, nil, false, err
		}
		var raw, stderr bytes.Buffer
		var stdoutWriter, stderrWriter, diagWriter io.Writer = &raw, &stderr, io.Discard
		if prefix != "" {
			files := make([]*os.File, 0, 3)
			for _, suffix := range []string{"stdout.log", "stderr.log", "diagnostics.log"} {
				f, e := os.OpenFile(prefix+suffix, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
				if e != nil {
					for _, opened := range files {
						_ = opened.Close()
					}
					return nil, nil, nil, false, e
				}
				files = append(files, f)
			}
			defer func() {
				for _, f := range files {
					_ = f.Close()
				}
			}()
			stdoutWriter, stderrWriter, diagWriter = files[0], files[1], files[2]
		}
		result, err := acp.Run(ctx, acp.Request{Command: c.Command, Workspace: root, Instructions: roleInstructions[req.Role], Schema: string(schema), Content: string(input), Model: c.Model, ReasoningEffort: c.ReasoningEffort, Stdout: stdoutWriter, Stderr: stderrWriter, Diagnostics: diagWriter, BeforePrompt: beforePrompt})
		return result.JSON, raw.Bytes(), stderr.Bytes(), result.PromptSent, err
	}
	out, stderr, started, err := invokeCommand(root, c, input)
	return out, out, stderr, started, err
}

func invokeCommand(root string, c roleConfig, input []byte) ([]byte, []byte, bool, error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cancel := func() {}
	if c.Timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(c.Timeout)*time.Second)
	}
	defer cancel()
	args := c.Command[1:]
	if c.Adapter == "codex" {
		var req struct {
			Role string `json:"role"`
		}
		if err := json.Unmarshal(input, &req); err != nil {
			return nil, nil, false, err
		}
		schema, err := outputSchema(req.Role)
		if err != nil {
			return nil, nil, false, err
		}
		tmp := filepath.Join(root, "tmp")
		if err = os.MkdirAll(tmp, 0700); err != nil {
			return nil, nil, false, err
		}
		dir, err := os.MkdirTemp(tmp, "agent-goal-schema-")
		if err != nil {
			return nil, nil, false, err
		}
		defer os.RemoveAll(dir)
		schemaPath := filepath.Join(dir, "schema.json")
		if err = os.WriteFile(schemaPath, schema, 0600); err != nil {
			return nil, nil, false, err
		}
		sandbox := "read-only"
		if req.Role == "worker" {
			sandbox = "workspace-write"
		}
		args = []string{"exec", "--ephemeral", "--color", "never", "--model", c.Model, "--sandbox", sandbox, "--cd", root}
		if c.ReasoningEffort != "" {
			args = append(args, "--config", "model_reasoning_effort="+c.ReasoningEffort)
		}
		args = append(args, "--output-schema", schemaPath, "-")
		input = append([]byte("Execute the role described in this request. Return only a JSON object without Markdown fences. Follow the instructions in the request.\n\n"), input...)
	}
	cmd := exec.Command(c.Command[0], args...)
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(string(input))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out, errout limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &errout
	if e := cmd.Start(); e != nil {
		return nil, nil, false, e
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var e error
	select {
	case e = <-done:
	case <-ctx.Done():
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		e = ctx.Err()
	}
	if out.exceeded {
		e = errors.New("stdout exceeds limit")
	}
	return out.Bytes(), errout.Bytes(), true, e
}

type limitedBuffer struct {
	data     []byte
	exceeded bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	const limit = 1 << 20
	if len(b.data)+n > limit {
		b.exceeded = true
		p = p[:maxInt(0, limit-len(b.data))]
	}
	b.data = append(b.data, p...)
	return n, nil
}
func (b *limitedBuffer) Bytes() []byte { return b.data }
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// meaningfulText accepts text or nonempty structured collections of text.
func meaningfulText(raw json.RawMessage) bool {
	var value interface{}
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	var valid func(interface{}) bool
	valid = func(v interface{}) bool {
		switch x := v.(type) {
		case string:
			return strings.TrimSpace(x) != ""
		case []interface{}:
			if len(x) == 0 {
				return false
			}
			for _, item := range x {
				if !valid(item) {
					return false
				}
			}
			return true
		case map[string]interface{}:
			if len(x) == 0 {
				return false
			}
			for key, item := range x {
				if strings.TrimSpace(key) == "" || !valid(item) {
					return false
				}
			}
			return true
		default:
			return false
		}
	}
	return valid(value)
}

func validate(root, role string, r roleResult) error {
	if strings.TrimSpace(r.Summary) == "" {
		return errors.New("missing summary")
	}
	validOutcome := false
	for _, outcome := range roleOutcomes[role] {
		if r.Outcome == outcome {
			validOutcome = true
			break
		}
	}
	if !validOutcome {
		return fmt.Errorf("invalid %s outcome", role)
	}
	switch role {
	case "planner":
		if r.Outcome == "work" && !meaningfulText(r.Assignment) {
			return errors.New("missing assignment")
		}
		if r.Outcome == "complete" && !meaningfulText(r.Evidence) {
			return errors.New("missing completion evidence")
		}
	case "worker":

	case "guard":

		if r.Outcome != "blocked" && !meaningfulText(r.Evidence) {
			return errors.New("missing guard evidence")
		}
	}
	if r.Outcome == "blocked" && strings.TrimSpace(r.Reason) == "" {
		return errors.New("missing blocked reason")
	}
	if len(r.Artifacts) > 32 {
		return errors.New("too many artifacts")
	}
	for _, p := range r.Artifacts {
		if _, _, e := readArtifact(root, p, role == "guard" && r.Outcome == "needs_work"); e != nil {
			return e
		}
	}
	return nil
}

var _ io.Writer = (*limitedBuffer)(nil)

// readArtifact bounds copied evidence and validates even missing paths against the workspace.
func readArtifact(root, name string, allowMissing bool) ([]byte, bool, error) {
	if strings.TrimSpace(name) == "" {
		return nil, false, errors.New("empty artifact path")
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, false, err
	}
	p := name
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	p = filepath.Clean(p)
	real, err := filepath.EvalSymlinks(p)
	if err != nil && allowMissing && os.IsNotExist(err) {
		parent, pe := filepath.EvalSymlinks(filepath.Dir(p))
		if pe != nil {
			return nil, false, err
		}
		real = filepath.Join(parent, filepath.Base(p))
		rel, re := filepath.Rel(root, real)
		if re != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return nil, false, errors.New("artifact outside workspace")
		}
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	rel, err := filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return nil, false, errors.New("artifact outside workspace")
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, errors.New("artifact is not a regular file")
	}
	f, err := os.Open(real)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, errors.New("artifact is not a regular file")
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) > limit {
		return nil, false, errors.New("artifact exceeds limit")
	}
	return data, false, nil
}
