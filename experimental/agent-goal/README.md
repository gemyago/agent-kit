# Agent Goal experiment

Build the runner with Go 1.27 or newer from the repository root:

```sh
mkdir -p tmp
go -C experimental/agent-goal build -o ../../tmp/agent-goal .
```

The binary embeds its role prompts. Configure ACP v1 launchers, authentication and permissions in `agent-goal.json` in the target workspace. See the [configuration reference](../../skills/gak-agent-goal/references/configuration.md) for a complete Codex example, OpenCode and OMP setup, migration, and limits of verified behavior. The runner sends role instructions and a response schema through ACP and validates role results. It cancels interactive permission requests. The operator must configure and verify the launcher's access controls.

## Offline weather trial

The [goal](docs/trial-goal.md) uses a fixed [synthetic snapshot](docs/weather-snapshot.md). From the repository root, prepare a disposable workspace and configure its three roles using the reference above:

```sh
mkdir -p tmp/weather-trial
cp experimental/agent-goal/docs/weather-snapshot.md tmp/weather-trial/weather-snapshot.md
# Create tmp/weather-trial/agent-goal.json with authenticated launchers.
tmp/agent-goal register weather "$PWD/experimental/agent-goal/docs/trial-goal.md" --workspace "$PWD/tmp/weather-trial"
tmp/agent-goal run weather --workspace "$PWD/tmp/weather-trial" --rounds 1
tmp/agent-goal status weather --workspace "$PWD/tmp/weather-trial"
tmp/agent-goal journal weather --workspace "$PWD/tmp/weather-trial"
tmp/agent-goal run weather --workspace "$PWD/tmp/weather-trial"
tmp/agent-goal status weather --workspace "$PWD/tmp/weather-trial"
tmp/agent-goal journal weather --workspace "$PWD/tmp/weather-trial"
```

After the first run, inspect the Warsaw record, guard verdict and journal before resuming. After resuming, inspect each assignment and the final guard's comparison and ranking. The journal links to attempt logs under `.agent-goal/`; these may contain sensitive content. If a worker outcome is uncertain, inspect its effects and resume with `--reconcile 'what happened'`.

See the [design plan](docs/plan.md) for background.
