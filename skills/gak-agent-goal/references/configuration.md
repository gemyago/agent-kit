# Runner configuration

Create `agent-goal.json` in the target workspace. This complete example uses an operator-installed Codex ACP launcher. Replace its absolute path, model and effort with values supported by your launcher and account. The operator configures authentication and permissions; the runner does not approve permission requests. Planner and guard have read-only access, while the worker may write in the workspace.

```json
{
  "planner": {"adapter": "acp", "command": ["env", "INITIAL_AGENT_MODE=read-only", "/absolute/path/to/codex-acp"], "model": "gpt-6-luna", "reasoning_effort": "high", "timeout_seconds": 900},
  "worker": {"adapter": "acp", "command": ["env", "INITIAL_AGENT_MODE=workspace-write", "/absolute/path/to/codex-acp"], "model": "gpt-6-luna", "reasoning_effort": "medium", "timeout_seconds": 900},
  "guard": {"adapter": "acp", "command": ["env", "INITIAL_AGENT_MODE=read-only", "/absolute/path/to/codex-acp"], "model": "gpt-6-luna", "reasoning_effort": "high", "timeout_seconds": 900}
}
```

For ACP, model and reasoning effort are optional. An installed and authenticated Codex can instead use the built-in form, which requires a nonblank model, for example `{"adapter":"codex","model":"gpt-6-luna","timeout_seconds":900}`. A plain external JSON protocol command uses `{"command":["/absolute/path/to/agent"],"timeout_seconds":900}` without adapter, model or reasoning effort. Configure each of the three roles separately.
