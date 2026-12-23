//go:build acp_integration

package agentgoal

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestACPIntegrationCheck(t *testing.T) {
	const roleTimeout = 60 // seconds
	for _, provider := range []struct {
		name, executableEnv                string
		launcher                           []string
		plannerMode, workerMode, guardMode string
	}{
		{
			name: "OMP", executableEnv: "AGENT_GOAL_OMP_BIN",
			launcher: []string{
				"omp", "--mode", "acp", "--no-session", "--no-extensions",
				"--only-mcp", "__agent_goal_none__", "--no-lsp", "--offline",
				"--approval-mode", "write", "--tools", "read,grep,glob,edit,write",
			},
			plannerMode: "plan", workerMode: "default", guardMode: "plan",
		},
		{
			name: "ClaudeCodeACP", executableEnv: "AGENT_GOAL_CLAUDE_ACP_BIN",
			launcher:    []string{"claude-agent-acp"},
			plannerMode: "plan", workerMode: "acceptEdits", guardMode: "plan",
		},
		{
			name: "CodexACP", executableEnv: "AGENT_GOAL_CODEX_ACP_BIN",
			launcher:    []string{"codex-acp"},
			plannerMode: "read-only", workerMode: "workspace-write", guardMode: "read-only",
		},
	} {
		t.Run(provider.name, func(t *testing.T) {
			if path := os.Getenv(provider.executableEnv); path != "" {
				if !filepath.IsAbs(path) {
					t.Fatalf("%s must be an absolute executable path", provider.executableEnv)
				}
				provider.launcher[0] = path
			}
			cfg := config{
				Planner: roleConfig{Mode: provider.plannerMode, Timeout: roleTimeout},
				Worker:  roleConfig{Mode: provider.workerMode, Timeout: roleTimeout},
				Guard:   roleConfig{Mode: provider.guardMode, Timeout: roleTimeout},
			}
			cfg.Agent.ACP = provider.launcher
			dir := workspaceTestDir(t)
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(configPath(dir), data, 0600); err != nil {
				t.Fatal(err)
			}

			// TestCheckProcess calls Run with the real check command and an explicit workspace.
			// Give the runner time to clean up its launcher after the per-role deadlines.
			ctx, cancel := context.WithTimeout(t.Context(), (3*roleTimeout+10)*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCheckProcess$")
			cmd.Env = append(os.Environ(), "AG_CHECK_WORKSPACE="+dir)
			if provider.name == "ClaudeCodeACP" {
				claude := os.Getenv("CLAUDE_CODE_EXECUTABLE")
				if claude == "" {
					claude = "claude"
				}
				path, err := exec.LookPath(claude)
				if err != nil {
					t.Fatalf("find Claude Code (install claude or set CLAUDE_CODE_EXECUTABLE): %v", err)
				}
				cmd.Env = append(cmd.Env, "CLAUDE_CODE_EXECUTABLE="+path, "CLAUDE_AGENT_ACP_PROTOCOL=v1")
			}
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			if err := cmd.Run(); err != nil {
				if ctx.Err() != nil {
					err = ctx.Err()
				}
				t.Fatalf("check failed: %v\n%s%s\nVerify the launcher (%s) and its authentication; see the experiment README.", err, stderr.String(), stdout.String(), provider.executableEnv)
			}
			t.Logf("\n%s%s", stderr.String(), stdout.String())
			for _, role := range []string{"planner", "worker", "guard"} {
				if !strings.Contains(stdout.String(), "check "+role+": passed\n") {
					t.Errorf("check did not report success for %s", role)
				}
			}
		})
	}
}
