# Agent Goal

Give Agent Goal a Markdown file describing the work and how to check it. A planner picks the next task, a worker does it, and an independent reviewer (the guard) checks the result. The runner saves progress in the workspace so you can resume in a new session.

## Try the weather demo

The [trial goal](docs/trial-goal.md) turns a fixed snapshot into three city records and a ranked report. Pause after the first city, then resume and check the result. The demo makes real model requests but doesn't fetch weather data.

You'll need an [authenticated ACP launcher](#choose-a-launcher) and Go 1.27 or newer. Go can select the right toolchain automatically. The examples use the local checkout from the repository root. You can also run the [public Go module](https://github.com/gemyago/agent-kit/tree/main/experimental/agent-goal) directly without cloning the repository.

Start with an empty `tmp/weather-trial` directory. If you've used it before, choose a fresh path throughout the example.

```sh
go -C experimental/agent-goal version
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
go -C experimental/agent-goal run . setup --workspace "$PWD/tmp/weather-trial"
```

Open `tmp/weather-trial/.agent-goal/agent-goal.json`. The draft uses `codex-acp`. For OMP, change just `agent.acp` to `["omp", "acp"]`. For Claude Code, see [the adapter setup](#claude-code). Leave the role settings alone to use your launcher's models.

Use a trusted launcher profile. All roles share its permissions. The planner and guard are asked not to write, but the workspace is **not a sandbox**. Ensure the worker can create files and the guard can read them without interactive approval. `check` only tests startup, authentication, role settings and a model reply.

```sh
go -C experimental/agent-goal run . check --workspace "$PWD/tmp/weather-trial"
```

Once all three roles pass, register the goal and run one round. `register` saves a copy of the goal and prints nothing on success.

```sh
go -C experimental/agent-goal run . register weather "$PWD/experimental/agent-goal/docs/trial-goal.md" --workspace "$PWD/tmp/weather-trial"
go -C experimental/agent-goal run . run weather --workspace "$PWD/tmp/weather-trial" --rounds 1
go -C experimental/agent-goal run . status weather --workspace "$PWD/tmp/weather-trial"
go -C experimental/agent-goal run . journal weather --workspace "$PWD/tmp/weather-trial"
```

Expect `weather: paused, phase planner; round limit reached`. Compare `tmp/weather-trial/records/warsaw.md` with the snapshot and the guard's verdict. Warsaw's high should be 25 C.

Resume the same goal:

```sh
go -C experimental/agent-goal run . run weather --workspace "$PWD/tmp/weather-trial"
go -C experimental/agent-goal run . status weather --workspace "$PWD/tmp/weather-trial"
go -C experimental/agent-goal run . journal weather --workspace "$PWD/tmp/weather-trial"
```

Look for `weather: complete, phase complete` and a final `guard verified` after `planner complete`. Open `tmp/weather-trial/report.md`. It should list Lisbon (30 C), Warsaw (25 C) and London (21 C), in that order, and identify the data as synthetic. If the run paused again, [inspect the pause before retrying](../../skills/gak-agent-goal/references/execution.md).

## Choose a launcher

Authenticate in the environment where you'll run Agent Goal. Set `agent.acp` to the command and argument array, not a shell string. Use absolute executable paths for tools outside `PATH`. Keep credentials out of the config.

### Codex

Install [Codex ACP](https://github.com/agentclientprotocol/codex-acp#installation) and authenticate Codex. Check `codex-acp --version`. The generated `["codex-acp"]` needs no change if the executable is on `PATH`.

### OMP

Install [OMP](https://github.com/can1357/oh-my-pi), check `omp --version` and configure provider access with `omp login` or your provider's environment variables. Use `["omp", "acp"]`. If you use a named profile, set `OMP_PROFILE` for both login and launch. The profile controls tools, permissions and session storage. Use `omp models` to find model IDs if you want to override the default.

### Claude Code

Use [Claude Agent ACP](https://github.com/agentclientprotocol/claude-agent-acp) with Node.js 22+ and [authenticated Claude Code](https://code.claude.com/docs/en/authentication) 2.1.327+. The example pins the adapter tested with Claude Code 2.1.357. From the repository root:

```sh
npm install --prefix "$PWD/tmp/claude-acp" --omit=optional --ignore-scripts --no-audit --no-fund --save-exact @agentclientprotocol/claude-agent-acp@0.119.2
command -v claude
claude --version
claude auth status
```

Set `agent.acp` to this array, substituting the two absolute paths:

```json
[
  "env",
  "CLAUDE_AGENT_ACP_PROTOCOL=v1",
  "CLAUDE_CODE_EXECUTABLE=/absolute/path/to/claude",
  "/absolute/path/to/agent-kit/tmp/claude-acp/node_modules/.bin/claude-agent-acp"
]
```

The adapter skips the workspace trust dialog. Review hooks, credential helpers, [permissions](https://code.claude.com/docs/en/permissions) and [sandbox settings](https://code.claude.com/docs/en/sandboxing) before launching. Use the same provider settings and `CLAUDE_CONFIG_DIR` as for `claude auth status`.

## Use your own goal

You can ask an agent to [operate the runner for you](../../skills/gak-agent-goal/SKILL.md) or use the CLI directly.

- [Write a goal](../../skills/gak-agent-goal/references/goal.md) with an inventory, checks and a stopping rule. The agents interpret the Markdown; the runner doesn't enforce a particular task order.
- [Configure models, effort and permissions](../../skills/gak-agent-goal/references/configuration.md) for the target workspace. `setup` preserves an existing config.
- [Run, resume or recover](../../skills/gak-agent-goal/references/execution.md) after a pause, an uncertain worker outcome or a background notification.

Each attempt gets a fresh session. The runner reuses the launcher process if it can close sessions. Without session close, `check` starts another launcher after two sessions; `run` pauses before a third attempt on that connection. Resume to open a new one. Closing a session doesn't erase transcripts. The journal links to attempt results and logs under `.agent-goal/`; treat them as sensitive.

## Test the integrations

The live suite runs `check` for all three launchers. It uses real credentials and may incur charges. Plain `go test ./...` and installation tests don't run it.

```sh
mkdir -p tmp/go-acp
GOTMPDIR="$PWD/tmp/go-acp" go -C experimental/agent-goal test \
  -tags=acp_integration -count=1 -timeout=10m -v \
  -run '^TestACPIntegrationCheck$' ./internal/agentgoal
```

To test just OMP, use `-run '^TestACPIntegrationCheck$/^OMP$'`. The other subtests are `ClaudeCodeACP` and `CodexACP`.

| Executable on `PATH` | Override with an absolute path |
| --- | --- |
| `omp` | `AGENT_GOAL_OMP_BIN` |
| `claude-agent-acp` | `AGENT_GOAL_CLAUDE_ACP_BIN` |
| `claude` | `CLAUDE_CODE_EXECUTABLE` |
| `codex-acp` | `AGENT_GOAL_CODEX_ACP_BIN` |

For the local adapter install above, export `AGENT_GOAL_CLAUDE_ACP_BIN="$PWD/tmp/claude-acp/node_modules/.bin/claude-agent-acp"` before running the suite. Tests use the launchers' defaults with a 60-second timeout per role and temporary workspaces under `tmp/`. A missing launcher, authentication failure or bad reply fails the selected test.
