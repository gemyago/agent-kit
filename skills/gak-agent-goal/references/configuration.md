# Runner configuration

Run `agent-goal setup --workspace <path>` after choosing the runner and target workspace. Run and check use only `.agent-goal/agent-goal.json`. Setup creates a draft there when the nested file is absent and preserves it when it already exists. A root `agent-goal.json` is left untouched. Setup does not launch ACP or modify goal records. Review the launcher command and role settings in a new draft, then run `agent-goal check --workspace <path>` before registering or running a goal. Setup and check take no goal ID.

The draft uses one shared ACP v1 launcher over stdio in `agent.acp`. Edit its argument array for the launcher you intend to run. Keep `mode`, `model`, `reasoning_effort`, and `timeout_seconds` on each role. Planner and guard default to `read-only`; worker defaults to `workspace-write`. Model and reasoning effort are empty so the launcher can use its defaults. Each role timeout is 900 seconds.

```json
{
  "agent": {"acp": ["codex-acp"]},
  "planner": {"mode": "read-only", "model": "", "reasoning_effort": "", "timeout_seconds": 900},
  "worker": {"mode": "workspace-write", "model": "", "reasoning_effort": "", "timeout_seconds": 900},
  "guard": {"mode": "read-only", "model": "", "reasoning_effort": "", "timeout_seconds": 900}
}
```

Authentication and permission controls belong to the launcher. Check exercises launcher startup, authentication, settings, and a minimal model reply for each role; it does not verify permission boundaries. Check prints launcher start and ready messages, including elapsed initialization time, to stderr for each launcher process it actually starts. This includes a new process started after a session-close rollover. Passing role results stay on stdout, and failures identify the role and stage. Configure and verify the desired read and write boundaries separately with the launcher's own controls. Agent Goal cancels interactive permission requests.

Nonempty `mode`, `model`, and `reasoning_effort` values must match choices advertised by the launcher. Empty values leave the launcher in control. Mode selection can change the selected model and available reasoning levels. If selecting a mode changes an explicitly requested model or effort, the runner tries once to restore the changed settings, model before effort. An unavailable setting or a combination that does not stay in effect stops the attempt before prompting. Unsupported role-level launcher settings are rejected before ACP starts; configuration uses only the shared `agent.acp` field.

## Codex ACP

Install the [Codex ACP launcher](https://github.com/agentclientprotocol/codex-acp#installation), authenticate Codex, and check `codex-acp --version`. For example, `npm install -g @agentclientprotocol/codex-acp` installs it on PATH. Use an absolute launcher path in `agent.acp` if needed, for example `"acp": ["/absolute/path/to/codex-acp"]`.

The runner starts one launcher process per invocation and opens a fresh session for each attempt. A resumed invocation starts a new process and fresh sessions. When session close is unsupported or reported unavailable, the runner permits at most two sessions on that connection; a further attempt fails and pauses the run before prompting. Resuming starts another launcher. Failed attempts also invalidate the connection.

Codex ACP 2.17.0 completed a 14-session workflow with advertised role modes and successful session closes. A separate local probe observed read-only command denial and a worker write boundary for specific paths. These observations do not guarantee enforcement in other environments. Verify launcher controls for your workspace.

Logs can contain sensitive workspace content. Inspect journal attempt logs when reviewing authentication, option, permission, and interrupted-turn failures.
