# Agent Goal experiment

Build the runner with Go 1.27 or newer from the repository root:

```sh
mkdir -p tmp
go -C experimental/agent-goal build -o ../../tmp/agent-goal .
```

The binary embeds its role prompts. Choose the runner and target workspace, then run `setup --workspace <path>`. The runner reads only `.agent-goal/agent-goal.json`: setup creates an editable draft there when absent and preserves it when present. Any root `agent-goal.json` is left untouched, and setup does not launch ACP. The draft uses `["codex-acp"]` as the shared `agent.acp` launcher, with empty model and effort and a 900-second timeout for each role. To use another launcher, replace `agent.acp` as shown below.

Use the [configuration reference](../../skills/gak-agent-goal/references/configuration.md) to review settings, then run `check --workspace <path>` before registering or running a goal. Each role inherits the launcher's session defaults unless you set `model` or `reasoning_effort`. The runner applies the model first, then the effort using the choices available after model selection. It stops before prompting if an explicit choice is unavailable, refused, or does not remain in effect.

Check exercises launcher startup, authentication, settings, and a minimal model reply for each role. It asks the model to reply without tools, but does not disable tool use or prevent startup hooks or MCP servers from running. It prints each launcher start and ready event (including initialization time) to stderr; passing role results stay on stdout. A passing check does not verify actual access or isolation.

The planner and guard are instructed not to write. These instructions do not enforce isolation, and the runner does not impose separate permissions by role. It cancels interactive permission requests but cannot prevent actions the launcher authorizes without asking. Use a trusted caller-configured launcher and verify any required access boundaries. Before registering, separately confirm that the guard can read the required evidence and run the required checks without interaction and that the worker can make the required writes without interaction.

The runner opens a fresh session for each attempt and reuses the launcher when sessions can be closed. When session close is unavailable, `check` starts a new launcher after two sessions. A goal `run` instead pauses with an error before prompting on the third attempt on that connection; resume to start another launcher. Failed attempts also invalidate the connection.

Attempt protocol frames and diagnostics are bounded separately at 1 MiB each; shared launcher stderr is bounded at 1 MiB per connection and recorded separately from attempt logs. Logs may contain sensitive content. In the matched local trials, shared setup saved about 19 seconds across 14 sessions; prompt and wall times varied.

For durable background execution with a documented origin-resuming notification, `run <goal-id> --workspace <path> --on-exit <executable>` invokes the executable directly once after an accepted run completes, pauses orderly, or fails. State and logs are written and the workspace lock is released first. The executable receives `AGENT_GOAL_ID`, absolute `AGENT_GOAL_WORKSPACE`, and `AGENT_GOAL_OUTCOME` (`complete`, `paused` or `failed`). A run invocation error can accompany a complete persisted goal; hook errors are reported separately and do not replace the run outcome. A hard kill, intake rejection, or failure to resolve an absolute workspace can prevent delivery. Inspect status and journal after notification. Use foreground execution otherwise.

## OMP ACP

Use an installed [OMP](https://github.com/can1357/oh-my-pi) executable on `PATH` or put its absolute path in `agent.acp`. OMP 19.8.12 was tested over ACP v1 with `omp acp`. Check `omp --version` and set up provider access in the environment that will run Agent Goal. Use an existing authenticated OMP profile, `omp login` for a supported OAuth provider, or the provider's credential environment variables. If you use a named profile, use that same profile for login and launch (set `OMP_PROFILE` in the runner environment). Do not put credentials in `agent.acp`; the runner does not log in for you.

Run `tmp/agent-goal setup --workspace /absolute/path/to/workspace`, then replace that workspace's `.agent-goal/agent-goal.json` with this example for a trusted, disposable workspace:

```json
{
  "agent": {"acp": ["omp", "acp"]},
  "planner": {"model": "", "reasoning_effort": "", "timeout_seconds": 900},
  "worker": {"model": "", "reasoning_effort": "", "timeout_seconds": 900},
  "guard": {"model": "", "reasoning_effort": "", "timeout_seconds": 900}
}
```

This invocation uses your normal OMP profile. Its settings determine what starts, which tools and permissions are available, and what session data OMP saves. Use only trusted profiles and workspaces. If you need restrictions, set them deliberately through OMP's profile or launcher controls. Verify the file, process, and network boundaries you need independently before unattended runs.

Run `tmp/agent-goal check --workspace /absolute/path/to/workspace`. The example leaves model and effort to OMP for all roles. To pin either, use the exact model ID and effort value advertised by OMP for the selected model. Use `omp models` to find model IDs; verify the combination with `check`. OMP 19.8.12 supports `session/close`; the tested launcher reused one process for all three check roles. Closing a session does not guarantee transcript deletion; Agent Goal also writes its own attempt logs when running a goal.

## Claude Code ACP

Use the maintained [Claude Agent ACP adapter](https://github.com/agentclientprotocol/claude-agent-acp). The npm setup below uses Node.js 22 or newer and an existing Claude Code 2.1.327 or newer. Adapter 0.119.2 was tested with Claude Code 2.1.357. From the repository root:

```sh
npm install --prefix "$PWD/tmp/claude-acp" --omit=optional --ignore-scripts --no-audit --no-fund --save-exact @agentclientprotocol/claude-agent-acp@0.119.2
command -v claude
claude --version
claude auth status
```

Authenticate Claude Code first using its [supported authentication setup](https://code.claude.com/docs/en/authentication). Run `claude auth status` in the same environment the runner will inherit, including any provider settings or `CLAUDE_CONFIG_DIR` you use. The runner does not log in for you. Keep credentials out of the runner config.

Run `tmp/agent-goal setup --workspace /absolute/path/to/workspace`. Edit that workspace's `.agent-goal/agent-goal.json` as shown below, substituting the absolute paths to the installed `claude` and the adapter's `node_modules/.bin/claude-agent-acp`. Empty model and reasoning effort leave the launcher defaults in place for all roles.

```json
{
  "agent": {
    "acp": [
      "env",
      "CLAUDE_AGENT_ACP_PROTOCOL=v1",
      "CLAUDE_CODE_EXECUTABLE=/absolute/path/to/claude",
      "/absolute/path/to/agent-kit/tmp/claude-acp/node_modules/.bin/claude-agent-acp"
    ]
  },
  "planner": {"model": "", "reasoning_effort": "", "timeout_seconds": 900},
  "worker": {"model": "", "reasoning_effort": "", "timeout_seconds": 900},
  "guard": {"model": "", "reasoning_effort": "", "timeout_seconds": 900}
}
```

Run `tmp/agent-goal check --workspace /absolute/path/to/workspace` before registering a goal. The adapter skips the workspace trust dialog and can run commands from Claude settings, including hooks and credential helpers. Use trusted folders only. Configure and independently test [Claude Code permission rules](https://code.claude.com/docs/en/permissions) and [sandboxing](https://code.claude.com/docs/en/sandboxing), or external isolation, before unattended runs. Test native file tools as well as shell commands against the boundaries you need.

The tested adapter supports `session/close`: each attempt gets a fresh session, and successful closes allow reuse of the launcher beyond two sessions. Closing a session does not delete its saved transcript or undo changes.

## Codex ACP

Install the [Codex ACP launcher](https://github.com/agentclientprotocol/codex-acp#installation), authenticate Codex, and check `codex-acp --version`. For example, `npm install -g @agentclientprotocol/codex-acp` installs it on `PATH`. Use an absolute launcher path in `agent.acp` if needed, for example `"acp": ["/absolute/path/to/codex-acp"]`.

Run `tmp/agent-goal check --workspace /absolute/path/to/workspace` before registering a goal. Verify that your launcher settings allow the specific guard checks and worker writes needed in that workspace.

## Opt-in real ACP integration tests

From the repository root, run the real `check` command against OMP, Claude Code ACP, and Codex ACP:

```sh
mkdir -p tmp/go-acp
GOTMPDIR="$PWD/tmp/go-acp" go -C experimental/agent-goal test -tags=acp_integration -count=1 -timeout=10m -v -run '^TestACPIntegrationCheck$' ./internal/agentgoal
```

Plain `go test ./...` and the installation tests do not run this suite. To run just one launcher, replace the `-run` value with `'^TestACPIntegrationCheck$/^OMP$'`, `'^TestACPIntegrationCheck$/^ClaudeCodeACP$'`, or `'^TestACPIntegrationCheck$/^CodexACP$'`.

- Use the launchers and authentication described above. The tests look for `omp`, `claude-agent-acp`, and `codex-acp` on `PATH`. Set `AGENT_GOAL_OMP_BIN`, `AGENT_GOAL_CLAUDE_ACP_BIN`, or `AGENT_GOAL_CODEX_ACP_BIN` to an absolute executable path to override the corresponding lookup. For the local Claude adapter install above, set `AGENT_GOAL_CLAUDE_ACP_BIN="$PWD/tmp/claude-acp/node_modules/.bin/claude-agent-acp"` (export it or prefix the test command). The adapter uses ACP v1 and the `claude` on `PATH` unless you set `CLAUDE_CODE_EXECUTABLE` to an absolute path.
- The OMP test uses bare `omp acp`, without adding restrictions. All roles use the launchers' configured defaults and have a 60-second timeout. Missing launchers, unavailable authentication, or bad replies fail the selected subtest; none are skipped after opt-in.
- Each check gets a temporary workspace and nested runner config under `tmp/`. The tests inherit your launcher settings and credentials and make live model requests, which may incur charges. Use only trusted local executables and reviewed launcher profiles. The tests do not log in or rewrite launcher settings, but the launchers may retain sessions or other state in their own homes. The temporary workspace is not a sandbox.

## Offline weather trial

The [goal](docs/trial-goal.md) uses a fixed synthetic snapshot. From the repository root, create the snapshot and disposable workspace, then run setup. Review the draft at `tmp/weather-trial/.agent-goal/agent-goal.json`, edit the shared `agent.acp` launcher command and role settings as needed, and run check. Before registering, verify that the worker can write the trial outputs and the guard can inspect the snapshot and outputs, all without interaction:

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
