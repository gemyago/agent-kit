# Agent Goal experiment

Build the runner with Go 1.27 or newer from the repository root:

```sh
mkdir -p tmp
go -C experimental/agent-goal build -o ../../tmp/agent-goal .
```

Create `agent-goal.json` in the workspace where the goal will run. This example uses the source checkout's Codex adapter with `gpt-6-luna` for each role.

```json
{
  "planner": {"command": ["python3", "./experimental/agent-goal/adapters/codex.py", "--model", "gpt-6-luna", "planner"], "timeout_seconds": 900},
  "worker": {"command": ["python3", "./experimental/agent-goal/adapters/codex.py", "--model", "gpt-6-luna", "worker"], "timeout_seconds": 900},
  "guard": {"command": ["python3", "./experimental/agent-goal/adapters/codex.py", "--model", "gpt-6-luna", "guard"], "timeout_seconds": 900}
}
```

The Go binary launches role commands as separate processes in the goal workspace. To use the Codex adapter with a standalone binary, ship `adapters/codex.py` alongside the binary and put the script's absolute path in `agent-goal.json`. Python 3 and an authenticated `codex` executable must be on `PATH`.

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
