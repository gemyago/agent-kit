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

Reasoning effort is optional; when omitted Codex uses its default. Supported values are `none`, `minimal`, `low`, `medium`, `high`, and `xhigh`; model availability may vary. Each role may instead use `"command": ["executable", "arguments"]` for an external adapter using the existing stdin/stdout JSON protocol. For example, the legacy Python adapter remains available at `adapters/codex.py`. Do not combine `command` with `adapter`, `model`, or `reasoning_effort` for the same role.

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
