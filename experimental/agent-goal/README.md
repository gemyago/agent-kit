# Agent Goal experiment

Build the runner with Go 1.27 or newer from the repository root:

```sh
mkdir -p tmp
go -C experimental/agent-goal build -o ../../tmp/agent-goal .
```

Create `agent-goal.json` in the workspace. The built-in adapter uses an installed, authenticated `codex` on PATH. The binary contains its role prompts and can be copied without the checkout or Python.

```json
{
  "planner": {"adapter": "codex", "model": "gpt-6-luna", "reasoning_effort": "high", "timeout_seconds": 900},
  "worker": {"adapter": "codex", "model": "gpt-6-luna", "reasoning_effort": "medium", "timeout_seconds": 900},
  "guard": {"adapter": "codex", "model": "gpt-6-luna", "timeout_seconds": 900}
}
```

Reasoning effort is optional; when omitted Codex uses its default. Supported values are `none`, `minimal`, `low`, `medium`, `high`, and `xhigh`; model availability may vary. Each role may instead use `"command": ["executable", "arguments"]` for an external adapter using the existing stdin/stdout JSON protocol. For a plain command, omit `adapter`, `model`, and `reasoning_effort`. ACP roles use the configuration below.

## ACP launchers

For an ACP v1 agent, set both `adapter` and `command` on each role that uses it. The operator supplies the launcher, authentication and permissions. For example, install the [Codex ACP package](https://github.com/agentclientprotocol/codex-acp#installation) into a workspace-local directory:

```sh
npm_config_cache="$PWD/tmp/npm-cache" npm install --prefix "$PWD/tmp/acp-tools" --no-save @agentclientprotocol/codex-acp
```

Use an absolute launcher path in the role configuration. For a worker that needs to edit files, select workspace access explicitly.

```json
{
  "adapter": "acp",
  "command": ["env", "INITIAL_AGENT_MODE=workspace-write", "/absolute/path/to/tmp/acp-tools/node_modules/.bin/codex-acp"],
  "model": "gpt-6-luna",
  "reasoning_effort": "high",
  "timeout_seconds": 900
}
```

Use `INITIAL_AGENT_MODE=read-only` for read-only roles. The launcher can use existing Codex authentication. Check the [runtime options](https://github.com/agentclientprotocol/codex-acp#runtime-options) for supported modes and environment variables. Agent Goal does not approve permission requests. A request can prevent the turn from completing.

Model and effort are optional. The adapter selects advertised options after creating the session and stops before prompting if a requested value is unavailable. The Codex ACP 2.16.1 local probe accepted `gpt-6-luna` and `high` in read-only mode. Availability depends on the account and launcher version.

For failures, inspect the per-attempt stdout and stderr logs linked from the journal. ACP stdout contains protocol frames and may contain sensitive workspace content. ACP stderr contains the agent's raw stderr; client diagnostics are saved in a separate diagnostics log. The validated role result is saved separately. Check the error for unavailable options, permission requests, authentication failures or an interrupted turn before resuming.

See the [design plan](docs/plan.md) for the role protocol. With Codex installed and authenticated, use a disposable checkout for the [trial goal](docs/trial-goal.md). From the repository root, for example:

```sh
mkdir -p tmp
git worktree add --detach tmp/goal-trial HEAD
# Create tmp/goal-trial/agent-goal.json using the example above.
tmp/agent-goal register skill-links "$PWD/experimental/agent-goal/docs/trial-goal.md" --workspace "$PWD/tmp/goal-trial"
tmp/agent-goal run skill-links --workspace "$PWD/tmp/goal-trial" --rounds 1
tmp/agent-goal status skill-links --workspace "$PWD/tmp/goal-trial"
tmp/agent-goal journal skill-links --workspace "$PWD/tmp/goal-trial"
tmp/agent-goal run skill-links --workspace "$PWD/tmp/goal-trial"
```

The journal points to role records under the trial workspace's `.agent-goal/` directory. If a worker's outcome is uncertain, inspect its effects and resume with `--reconcile 'what happened'`.

## Migrating the Python adapter

The Python wrapper `adapters/codex.py` has been removed. For each role whose `command` explicitly invokes that script, replace the command with `"adapter": "codex"` and set the required `model` to the value previously passed to `--model`. You may also set `reasoning_effort` and `timeout_seconds` as shown above. Install and authenticate Codex separately. Alternatively configure an ACP launcher as described above; unrelated plain-command adapters continue to use the JSON protocol.
