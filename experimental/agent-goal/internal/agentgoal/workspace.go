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

const draftConfig = "{\n  \"agent\": {\"acp\": []},\n  \"planner\": {},\n  \"worker\": {},\n  \"guard\": {}\n}\n"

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
	data, err := os.ReadFile(filepath.Join(root, "agent-goal.json"))
	action := "copied existing config"
	if os.IsNotExist(err) {
		data = []byte(draftConfig)
		action = "created draft config"
	} else if err != nil {
		return err
	}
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
	fmt.Println(action+":", target)
	if action == "created draft config" {
		fmt.Println("Review the launcher and role settings in skills/gak-agent-goal/references/configuration.md, then run agent-goal check.")
	}
	return nil
}

func loadConfig(root string) (config, bool, error) {
	var cfg config
	path := filepath.Join(root, ".agent-goal", "agent-goal.json")
	fail := func(err error) (config, bool, error) {
		return cfg, false, fmt.Errorf("config %s: %w; run agent-goal setup --workspace %s and review the launcher and role settings in skills/gak-agent-goal/references/configuration.md", path, err, root)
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
	}
	if err = json.Unmarshal(b, &cfg); err != nil {
		return fail(err)
	}
	shared := cfg.Agent.ACP != nil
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
	if shared {
		if err = resolve(cfg.Agent.ACP); err != nil {
			return fail(err)
		}
	}
	for _, item := range []struct {
		name string
		c    *roleConfig
	}{{"planner", &cfg.Planner}, {"worker", &cfg.Worker}, {"guard", &cfg.Guard}} {
		c := item.c
		if c.Timeout < 0 || (c.Adapter != "" && c.Adapter != "acp") {
			return fail(fmt.Errorf("%s: invalid timeout or adapter", item.name))
		}
		if shared {
			if c.Command != nil || c.Adapter != "" {
				return fail(fmt.Errorf("%s: ambiguous shared and role ACP configuration", item.name))
			}
		} else if err = resolve(c.Command); err != nil {
			return fail(fmt.Errorf("%s: %w", item.name, err))
		}
	}
	return cfg, shared, nil
}

func checkWorkspace(root string) (resultErr error) {
	cfg, shared, err := loadConfig(root)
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
		req := acp.Request{Command: item.c.Command, Workspace: root, Instructions: "Do not use tools. Reply with exactly the requested JSON object.", Schema: `{"type":"object","properties":{"reply":{"const":"ok"}},"required":["reply"],"additionalProperties":false}`, Content: `Reply with {"reply":"ok"}. Do not use tools.`, Model: item.c.Model, ReasoningEffort: item.c.ReasoningEffort, Mode: item.c.Mode, Stdout: io.Discard, Stderr: io.Discard, Diagnostics: io.Discard, OnTiming: func(t acp.Timing) { stage = t.Stage }}
		var result acp.Result
		if shared {
			if conn != nil && !conn.Available() {
				err = conn.Close()
				conn = nil
			}
			if err == nil && conn == nil {
				conn, err = acp.Open(acp.Request{Command: cfg.Agent.ACP, Workspace: root, Stdout: io.Discard, Stderr: io.Discard, Diagnostics: io.Discard})
			}
			if err == nil {
				result, err = conn.Run(ctx, req)
			}
		} else {
			result, err = acp.Run(ctx, req)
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
