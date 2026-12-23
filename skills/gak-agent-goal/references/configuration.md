# Runner configuration

Run `agent-goal setup --workspace <path>` after choosing the runner and target workspace. Run and check use `.agent-goal/agent-goal.json`. Setup creates a draft there when no config exists; if only a root `agent-goal.json` exists, it copies that file into the store without changing the root file, replacing an existing nested config, or modifying goal records. Review the launcher and role settings when setup creates a draft, then run `agent-goal check --workspace <path>` before registering or running a goal. Setup and check take no goal ID. Check exercises launcher startup, authentication, settings and a model reply for each role. It does not test permission boundaries; configure and verify those separately with the launcher's own controls.

Use a shared ACP v1 launcher over stdio with `agent.acp`, or configure a `command` argument array for each role. `model`, `reasoning_effort`, and `timeout_seconds` are optional. Model and effort are selected from options advertised by the launcher; an unavailable requested value stops the run. Omit them to use launcher defaults. Authentication and permissions are launcher settings, not Agent Goal settings. Agent Goal cancels interactive permission requests.

Shared launcher example:

```json
{
  "agent": {"acp": ["codex-acp"]},
  "planner": {"mode": "read-only", "model": "gpt-6-luna", "reasoning_effort": "high", "timeout_seconds": 900},
  "worker": {"mode": "workspace-write", "model": "gpt-6-luna", "reasoning_effort": "medium", "timeout_seconds": 900},
  "guard": {"mode": "read-only", "model": "gpt-6-luna", "reasoning_effort": "high", "timeout_seconds": 900}
}
```

Per-role launcher example:

```json
{
  "planner": {"command": ["codex-acp"], "mode": "read-only", "model": "gpt-6-luna", "reasoning_effort": "high", "timeout_seconds": 900},
  "worker": {"command": ["codex-acp"], "mode": "workspace-write", "model": "gpt-6-luna", "reasoning_effort": "medium", "timeout_seconds": 900},
  "guard": {"command": ["codex-acp"], "mode": "read-only", "model": "gpt-6-luna", "reasoning_effort": "high", "timeout_seconds": 900}
}
```

## Codex

Install the [Codex ACP launcher](https://github.com/agentclientprotocol/codex-acp#installation), authenticate Codex, and check `codex-acp --version`. For example, `npm install -g @agentclientprotocol/codex-acp` installs it on PATH. Use an absolute launcher path if needed.

The shared launcher normally runs one process per invocation, with a fresh session for each attempt. A resumed invocation starts a new process and fresh sessions. If session close is unsupported or reported unavailable, the runner permits at most two sessions on that connection; a further attempt fails and pauses the run before prompting. Resuming starts another launcher. Failed attempts also invalidate the connection. The runner checks the advertised role mode before prompting.

Codex ACP 2.17.0 completed a 14-session workflow with these advertised modes and successful session closes. A separate local probe observed read-only command denial and a worker write boundary for specific paths; this does not guarantee enforcement in other environments. Verify launcher controls for your workspace.

Existing per-role command configurations remain supported, including Codex commands with `INITIAL_AGENT_MODE`. They start a launcher per attempt. Do not mix per-role commands with `agent.acp`.

## OpenCode and OMP

Install and authenticate [OpenCode](https://opencode.ai/docs/cli/acp), including `opencode auth login`, then use `"command": ["opencode", "acp"]` in each role. Configure role-specific access in OpenCode before running; the command alone does not establish read-only or workspace-only access. OpenCode was not available locally for a turn or permission check.

Install and authenticate [OMP](https://github.com/can1357/oh-my-pi/blob/main/docs/cli-reference.md), then use `"command": ["omp", "acp", "--no-session"]` in each role. Review its [ACP approval settings](https://github.com/can1357/oh-my-pi/blob/main/docs/approval-mode.md#acp-sessions) and configure role-specific access before running. OMP 19.8.9 completed initialization and session creation locally and advertised mode, model, and thought level options; inference and permission enforcement were not tested. Do not assume its approval settings alone provide the desired sandbox.

For all launchers, verify that planner and guard have read-only access and worker writes are confined to the target workspace using the launcher's own controls. These examples do not prove enforcement. Logs can contain sensitive workspace content: inspect the journal's attempt logs for authentication, option, permission, and interrupted-turn failures.
