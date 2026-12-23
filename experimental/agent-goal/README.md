# Agent Goal experiment

Build the runner with Go 1.27 or newer from the repository root:

```sh
mkdir -p tmp
go -C experimental/agent-goal build -o ../../tmp/agent-goal .
```

The binary embeds its role prompts. Choose the runner and target workspace, then run `setup --workspace <path>`. The runner reads only `.agent-goal/agent-goal.json`: setup creates an editable draft there when absent and preserves it when present. Any root `agent-goal.json` is left untouched, and setup does not launch ACP. The draft sets `agent.acp` to `["codex-acp"]` as an example to edit, and gives each role `mode`, `model`, `reasoning_effort`, and `timeout_seconds`. Planner and guard default to `read-only`, worker to `workspace-write`, model and effort are empty, and each timeout is 900 seconds. Review the launcher command and role settings in the [configuration reference](../../skills/gak-agent-goal/references/configuration.md), then run `check --workspace <path>` before registering or running a goal. Check exercises launcher startup, authentication, settings, and a model reply for each role. It prints launcher start and ready progress, including elapsed initialization time, to stderr; passing role results remain on stdout. Configure and verify permission boundaries separately with the launcher's own controls. The runner cancels interactive permission requests.

With the shared `agent.acp` launcher, the runner opens a fresh session for each attempt. Check reports each actual launcher start and ready event, including a start after session-close rollover, on stderr. When session close is unavailable, a further attempt after two sessions fails and pauses the run before prompting; resuming starts another launcher. Failed attempts also invalidate the connection.

Attempt protocol frames and diagnostics are bounded separately at 1 MiB each; shared launcher stderr is bounded at 1 MiB per connection and recorded separately from attempt logs. Logs may contain sensitive content. In the matched unnoted local trials, shared setup saved about 19 seconds across 14 sessions; prompt and wall times varied. Codex ACP 2.17.0 was verified with fresh sessions and advertised role modes. No other launcher configuration is documented here as verified.

For durable background execution with a documented origin-resuming notification, `run <goal-id> --workspace <path> --on-exit <executable>` invokes the executable directly once after an accepted run completes, pauses orderly, or fails. State and logs are written and the workspace lock is released first. The executable receives `AGENT_GOAL_ID`, absolute `AGENT_GOAL_WORKSPACE`, and `AGENT_GOAL_OUTCOME` (`complete`, `paused` or `failed`). A run invocation error can accompany a complete persisted goal; hook errors are reported separately and do not replace the run outcome. A hard kill, intake rejection, or failure to resolve an absolute workspace can prevent delivery. Inspect status and journal after notification. Use foreground execution otherwise.

## Offline weather trial

The [goal](docs/trial-goal.md) uses a fixed synthetic snapshot. From the repository root, create the snapshot and disposable workspace, then run setup. Review the draft at `tmp/weather-trial/.agent-goal/agent-goal.json`, edit the shared `agent.acp` launcher command and each role setting as needed, and run check before registering the goal:

```sh
mkdir -p tmp/weather-trial
cat > tmp/weather-trial/weather-snapshot.md <<'SNAPSHOT'
# Weather trial snapshot

This is synthetic data created for the Agent Goal trial, not a real forecast or an observation. The common forecast date is 2026-07-15. Temperatures are fixed for reproducible offline use.

| City | Forecast date | High (C) | Provenance |
| --- | --- | ---: | --- |
| Warsaw | 2026-07-15 | 25 | Synthetic Agent Goal trial snapshot |
| London | 2026-07-15 | 21 | Synthetic Agent Goal trial snapshot |
| Lisbon | 2026-07-15 | 30 | Synthetic Agent Goal trial snapshot |
SNAPSHOT
go -C experimental/agent-goal/ run . setup --workspace "$PWD/tmp/weather-trial"
# Review and configure tmp/weather-trial/.agent-goal/agent-goal.json.
go -C experimental/agent-goal/ run . check --workspace "$PWD/tmp/weather-trial"
go -C experimental/agent-goal/ run . register weather "$PWD/experimental/agent-goal/docs/trial-goal.md" --workspace "$PWD/tmp/weather-trial"
go -C experimental/agent-goal/ run . run weather --workspace "$PWD/tmp/weather-trial" --rounds 1
go -C experimental/agent-goal/ run . status weather --workspace "$PWD/tmp/weather-trial"
go -C experimental/agent-goal/ run . journal weather --workspace "$PWD/tmp/weather-trial"
go -C experimental/agent-goal/ run . run weather --workspace "$PWD/tmp/weather-trial"
go -C experimental/agent-goal/ run . status weather --workspace "$PWD/tmp/weather-trial"
go -C experimental/agent-goal/ run . journal weather --workspace "$PWD/tmp/weather-trial"
```

The `--rounds 1` option demonstrates a pause and resume. After the first run, inspect the Warsaw record, guard verdict and journal before resuming. After resuming, inspect each assignment and the final guard's comparison and ranking. The journal links to attempt logs under `.agent-goal/`; these may contain sensitive content. If a worker outcome is uncertain, inspect its effects and resume with `--reconcile 'what happened'`.
