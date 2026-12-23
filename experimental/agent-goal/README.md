# Agent Goal experiment

Build the runner with Go 1.27 or newer from the repository root:

```sh
mkdir -p tmp
go -C experimental/agent-goal build -o ../../tmp/agent-goal .
```

The binary embeds its role prompts. Configure ACP v1 launchers, authentication and permissions in `agent-goal.json` in the target workspace. See the [configuration reference](../../skills/gak-agent-goal/references/configuration.md) for Codex, OpenCode, and OMP setup and limits of verified behavior. The runner sends role instructions and a response schema through ACP and validates role results. It cancels interactive permission requests. The operator must configure and verify the launcher's access controls.

With `agent.acp`, the runner normally starts one launcher process per invocation and opens a fresh session for each attempt; resuming starts a new process and fresh sessions. When session close is unsupported, a further attempt after two sessions fails and pauses the run before prompting; resuming starts a new connection. Failed attempts also invalidate the connection. Per-role commands remain supported and start a process per attempt.

Attempt protocol frames and diagnostics are bounded separately at 1 MiB each; shared launcher stderr is bounded at 1 MiB per connection and recorded separately from attempt logs. Logs may contain sensitive content. In the matched unnoted local trials, shared setup saved about 19 seconds across 14 sessions; prompt and wall times varied. Codex ACP 2.17.0 was verified with fresh sessions and advertised role modes; other launcher modes need their own verification.

## Offline weather trial

The [goal](docs/trial-goal.md) uses a fixed synthetic snapshot. From the repository root, create the snapshot and disposable workspace, then create `tmp/weather-trial/agent-goal.json` using the complete configuration reference above before running:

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
# Create tmp/weather-trial/agent-goal.json with authenticated launchers.
go -C experimental/agent-goal/ run . register weather "$PWD/experimental/agent-goal/docs/trial-goal.md" --workspace "$PWD/tmp/weather-trial"
 go -C experimental/agent-goal/ run . run weather --workspace "$PWD/tmp/weather-trial" --rounds 1
 go -C experimental/agent-goal/ run . status weather --workspace "$PWD/tmp/weather-trial"
 go -C experimental/agent-goal/ run . journal weather --workspace "$PWD/tmp/weather-trial"
 go -C experimental/agent-goal/ run . run weather --workspace "$PWD/tmp/weather-trial"
 go -C experimental/agent-goal/ run . status weather --workspace "$PWD/tmp/weather-trial"
 go -C experimental/agent-goal/ run . journal weather --workspace "$PWD/tmp/weather-trial"
```

The `--rounds 1` option demonstrates a pause and resume. After the first run, inspect the Warsaw record, guard verdict and journal before resuming. After resuming, inspect each assignment and the final guard's comparison and ranking. The journal links to attempt logs under `.agent-goal/`; these may contain sensitive content. If a worker outcome is uncertain, inspect its effects and resume with `--reconcile 'what happened'`.
