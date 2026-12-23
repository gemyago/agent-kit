# Runner configuration

Create `agent-goal.json` in the target workspace. Each role runs an ACP v1 launcher over stdio using a `command` argument array. `model`, `reasoning_effort`, and `timeout_seconds` are optional. Model and effort are selected from options advertised by the launcher; an unavailable requested value stops the run. Omit them to use launcher defaults. Authentication and permissions are launcher settings, not Agent Goal settings. Agent Goal cancels interactive permission requests.

## Codex

Install the [Codex ACP launcher](https://github.com/agentclientprotocol/codex-acp#installation), authenticate Codex, and check `codex-acp --version`. For example, `npm install -g @agentclientprotocol/codex-acp` installs it on PATH. Use an absolute launcher path if needed.

```json
{
  "planner": {"command": ["env", "INITIAL_AGENT_MODE=read-only", "codex-acp"], "model": "gpt-6-luna", "reasoning_effort": "high", "timeout_seconds": 900},
  "worker": {"command": ["env", "INITIAL_AGENT_MODE=workspace-write", "codex-acp"], "model": "gpt-6-luna", "reasoning_effort": "medium", "timeout_seconds": 900},
  "guard": {"command": ["env", "INITIAL_AGENT_MODE=read-only", "codex-acp"], "model": "gpt-6-luna", "reasoning_effort": "high", "timeout_seconds": 900}
}
```

The launcher's [runtime options](https://github.com/agentclientprotocol/codex-acp#runtime-options) describe these modes. Model access depends on the account. A prior local probe of codex-acp 2.16.1 accepted Luna and high effort in read-only mode; this does not establish permission enforcement for every environment. Check the launcher configuration and sandbox for your workspace before use.

## OpenCode and OMP

Install and authenticate [OpenCode](https://opencode.ai/docs/cli/acp), including `opencode auth login`, then use `"command": ["opencode", "acp"]` in each role. Configure role-specific access in OpenCode before running; the command alone does not establish read-only or workspace-only access. OpenCode was not available locally for a turn or permission check.

Install and authenticate [OMP](https://github.com/can1357/oh-my-pi/blob/main/docs/cli-reference.md), then use `"command": ["omp", "acp", "--no-session"]` in each role. Review its [ACP approval settings](https://github.com/can1357/oh-my-pi/blob/main/docs/approval-mode.md#acp-sessions) and configure role-specific access before running. OMP 19.8.9 completed initialization and session creation locally and advertised mode, model, and thought level options; inference and permission enforcement were not tested. Do not assume its approval settings alone provide the desired sandbox.

For all launchers, verify that planner and guard have read-only access and worker writes are confined to the target workspace using the launcher's own controls. These examples do not prove enforcement. Logs can contain sensitive workspace content: inspect the journal's attempt logs for authentication, option, permission, and interrupted-turn failures.

## Migration

Replace the removed built-in `"adapter": "codex"` and Python `adapters/codex.py` configurations with an ACP launcher command as above, retaining model and effort only when advertised. The old plain-command JSON protocol is also removed: a bare command must point to an ACP v1 launcher before reuse. Existing explicit `"adapter": "acp"` configurations may be used during migration; new configurations omit the discriminator.
