# Prepare the workspace

The skill doesn't install the runner or the agent it launches. Use a trusted `agent-goal` binary, or build it with Go 1.27 or newer from a local agent-kit checkout:

```sh
# From the checkout root. Go may select the required toolchain automatically.
go -C experimental/agent-goal version
mkdir -p tmp
go -C experimental/agent-goal build -o "$PWD/tmp/agent-goal" .
```

Use that binary's absolute path in place of `agent-goal` in the commands below and in the [run guide](execution.md).

## Choose the launcher

```sh
workspace=/absolute/path/to/project
agent-goal setup --workspace "$workspace"
```

Review `$workspace/.agent-goal/agent-goal.json` with the operator. `setup` creates a draft only if absent. It doesn't start an agent, overwrite an existing config or use a root-level `agent-goal.json`.

- `agent.acp` is the command and arguments for one trusted ACP v1 launcher over standard input and output. Use its normal invocation as an array, not a shell command. Use an absolute executable path if it's not on `PATH`. Authenticate through the launcher, not the goal file.
- `planner`, `worker` and `guard` each have `model`, `reasoning_effort` and `timeout_seconds`. The draft gives each attempt 900 seconds. Leave model and effort empty to inherit the launcher's choices. To override them, use exact advertised values. The runner selects the model first, then the effort available for that model. It stops before prompting if either requested value can't be applied and verified.

## Check two different things

**Can each role answer?** Run `agent-goal check --workspace "$workspace"`. Expect one `passed` line each for planner, worker and guard. Launcher startup and timing go to stderr. A failure names the role and stage. This is a real model request that asks for a reply without tools; startup hooks and tools are not disabled.

**Can the work actually run unattended?** Verify the required operations under the same launcher settings. For the [migration example](goal.md), try a disposable edit and make sure the guard can inspect the diff and run the tests without a prompt. A successful `check` proves neither. If the guard cannot run a check, agree on evidence it can independently verify against the same criterion. If that's impossible, or the worker can't write, stop before registration and explain the blocker.

All roles share the launcher's permissions. The planner and guard are instructed not to write. Agent Goal cancels interactive permission requests, but actions already allowed by the launcher can still run. Use a trusted workspace and enforce any required isolation outside the runner.

Next: [Register, run and resume](execution.md).
