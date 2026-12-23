package agentgoal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/gemyago/agent-kit/experimental/agent-goal/internal/acp"
)

const draftConfig = `{
  "agent": {"acp": ["codex-acp"]},
  "planner": {"mode": "read-only", "model": "", "reasoning_effort": "", "timeout_seconds": 900},
  "worker": {"mode": "workspace-write", "model": "", "reasoning_effort": "", "timeout_seconds": 900},
  "guard": {"mode": "read-only", "model": "", "reasoning_effort": "", "timeout_seconds": 900}
}
`

func setupWorkspace(root string) error {
	store, err := initStore(root)
	if err != nil {
		return err
	}
	target := filepath.Join(store, "agent-goal.json")
	if _, err = os.Lstat(target); err == nil {
		fmt.Println("config already in place:", target)
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	data := []byte(draftConfig)
	// Publish a fully written file with an exclusive hard link; concurrent setup
	// calls cannot replace a winner or expose a partially written configuration.
	scratch := filepath.Join(root, "tmp")
	if err = os.MkdirAll(scratch, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(scratch, "agent-goal-config-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Link(f.Name(), target); err != nil {
		if os.IsExist(err) {
			fmt.Println("config already in place:", target)
			return nil
		}
		return err
	}
	fmt.Println("created draft config:", target)
	fmt.Println("Review the launcher and role settings in skills/gak-agent-goal/references/configuration.md, then run agent-goal check.")
	return nil
}

func loadConfig(root string) (config, error) {
	var cfg config
	path := filepath.Join(root, ".agent-goal", "agent-goal.json")
	fail := func(err error) (config, error) {
		return cfg, fmt.Errorf("config %s: %w; run agent-goal setup --workspace %s and review the launcher and role settings in skills/gak-agent-goal/references/configuration.md", path, err, root)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return fail(err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(b, &fields); err != nil {
		return fail(err)
	}
	for _, role := range []string{"planner", "worker", "guard"} {
		v, ok := fields[role]
		if !ok || len(bytes.TrimSpace(v)) == 0 || bytes.TrimSpace(v)[0] != '{' {
			return fail(fmt.Errorf("missing or incomplete %s role", role))
		}
		var roleFields map[string]json.RawMessage
		if err = json.Unmarshal(v, &roleFields); err != nil {
			return fail(err)
		}
		for key := range roleFields {
			if strings.EqualFold(key, "command") || strings.EqualFold(key, "adapter") {
				return fail(fmt.Errorf("%s: role-level %s is unsupported; use agent.acp", role, key))
			}
		}
	}
	if err = json.Unmarshal(b, &cfg); err != nil {
		return fail(err)
	}
	resolve := func(command []string) error {
		if len(command) == 0 || strings.TrimSpace(command[0]) == "" {
			return errors.New("missing or incomplete ACP command")
		}
		if strings.Contains(command[0], "/") && !filepath.IsAbs(command[0]) {
			command[0] = filepath.Join(root, command[0])
		}
		path, err := exec.LookPath(command[0])
		if err != nil {
			return fmt.Errorf("invalid command %q: %w", command[0], err)
		}
		command[0] = path
		return nil
	}
	if err = resolve(cfg.Agent.ACP); err != nil {
		return fail(err)
	}
	for _, item := range []struct {
		name string
		c    *roleConfig
	}{{"planner", &cfg.Planner}, {"worker", &cfg.Worker}, {"guard", &cfg.Guard}} {
		c := item.c
		if c.Timeout < 0 {
			return fail(fmt.Errorf("%s: invalid timeout", item.name))
		}
	}
	return cfg, nil
}

func checkWorkspace(root string) (resultErr error) {
	cfg, err := loadConfig(root)
	if err != nil {
		return fmt.Errorf("check config: %w", err)
	}
	var conn *acp.Connection
	lastRole := "launcher"
	defer func() {
		if conn != nil {
			if err := conn.Close(); err != nil {
				resultErr = errors.Join(resultErr, fmt.Errorf("check %s (launcher close): %w", lastRole, err))
			}
		}
	}()
	for _, item := range []struct {
		name string
		c    roleConfig
	}{{"planner", cfg.Planner}, {"worker", cfg.Worker}, {"guard", cfg.Guard}} {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		if item.c.Timeout > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, time.Duration(item.c.Timeout)*time.Second)
			defer cancel()
		}
		lastRole = item.name
		stage := "launch_initialize"
		req := acp.Request{Workspace: root, Instructions: "Do not use tools. Reply with exactly the requested JSON object.", Schema: `{"type":"object","properties":{"reply":{"const":"ok"}},"required":["reply"],"additionalProperties":false}`, Content: `Reply with {"reply":"ok"}. Do not use tools.`, Model: item.c.Model, ReasoningEffort: item.c.ReasoningEffort, Mode: item.c.Mode, Stdout: io.Discard, Stderr: io.Discard, Diagnostics: io.Discard, OnTiming: func(t acp.Timing) { stage = t.Stage }}
		var result acp.Result
		if conn != nil && !conn.Available() {
			err = conn.Close()
			conn = nil
		}
		if err == nil && conn == nil {
			conn, err = acp.Open(acp.Request{Command: cfg.Agent.ACP, Workspace: root, Stdout: io.Discard, Stderr: io.Discard, Diagnostics: io.Discard, OnLauncherStart: launcherStart})
		}
		if err == nil {
			req.OnLauncherReady = launcherReady
			result, err = conn.Run(ctx, req)
		}
		stop()
		if err != nil {
			return fmt.Errorf("check %s (%s): %w", item.name, stage, err)
		}
		var reply struct {
			Reply string `json:"reply"`
		}
		decoder := json.NewDecoder(bytes.NewReader(result.JSON))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&reply); err != nil || reply.Reply != "ok" {
			return fmt.Errorf("check %s (reply): expected {\"reply\":\"ok\"}", item.name)
		}
		fmt.Printf("check %s: passed\n", item.name)
	}
	return nil
}
