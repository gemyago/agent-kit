# Agent Goal experiment

Build the runner with Go from this directory:

```sh
mkdir -p ../../tmp
go build -o ../../tmp/agent-goal .
```

Create `agent-goal.json` in the workspace where the goal will run. This example uses the included Codex adapter and the `gpt-6-luna` model for each role; adjust the adapter path if the workspace is not a checkout containing it.

```json
{
  "planner": {"command": ["python3", "./experimental/agent-goal/adapters/codex.py", "--model", "gpt-6-luna", "planner"], "timeout_seconds": 900},
  "worker": {"command": ["python3", "./experimental/agent-goal/adapters/codex.py", "--model", "gpt-6-luna", "worker"], "timeout_seconds": 900},
  "guard": {"command": ["python3", "./experimental/agent-goal/adapters/codex.py", "--model", "gpt-6-luna", "guard"], "timeout_seconds": 900}
}
```

With Codex installed and authenticated, use a disposable checkout for the [trial goal](trial-goal.md). From the repository root, for example:

```sh
mkdir -p tmp
git worktree add --detach tmp/goal-trial HEAD
# Create tmp/goal-trial/agent-goal.json using the example above.
tmp/agent-goal register skill-links "$PWD/experimental/agent-goal/trial-goal.md" --workspace "$PWD/tmp/goal-trial"
tmp/agent-goal run skill-links --workspace "$PWD/tmp/goal-trial" --rounds 1
tmp/agent-goal status skill-links --workspace "$PWD/tmp/goal-trial"
tmp/agent-goal journal skill-links --workspace "$PWD/tmp/goal-trial"
tmp/agent-goal run skill-links --workspace "$PWD/tmp/goal-trial"
```

The journal points to role records under the trial workspace's `.agent-goal/` directory. If a worker's outcome is uncertain, inspect its effects and resume with `--reconcile 'what happened'`.
