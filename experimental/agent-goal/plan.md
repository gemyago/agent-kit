# Agent Goal implementation plan

## Recommendation

Build `agent-goal` as a small Go CLI using local files and user-configured commands. The CLI owns the goal, invokes each role separately, records the result, and decides which role runs next. The planner makes work decisions within that loop. The same saved state and validated result always produce the same transition. Individual agent responses can vary.

| Existing option | Fit for this project |
| --- | --- |
| Dagu | Closest Go option. It already runs external commands, records file-backed history, and can repeat a sub-workflow. A fixed workflow could run the three roles. Goal registration, the compact journal, and recovery after an uncertain worker result would still need custom code. Its Agent DAG mode lets a model pick the next action. [Overview](https://docs.dagu.sh/overview/) · [Agent loops](https://docs.dagu.sh/ai/loops/) |
| Hats (formerly Ralph Orchestrator) | Closest agent-specific option. It supports per-role backends, iteration limits, and event-driven handoffs. Its model-emitted events and fallback coordinator would need adaptation to enforce a fixed transition table and a guard-only completion gate. [Hats](https://hats.sh/) · [Coordination patterns](https://github.com/mikeyobrien/ralph-orchestrator/blob/main/docs/concepts/coordination-patterns.md) |
| Agent Orchestrator | Has persistent runs, typed actions, a reviewer, and a CLI. Its orchestration engine runs in a local Node.js daemon with specific agent backends. [Project overview](https://github.com/ralphkrauss/agent-orchestrator) · [Orchestration engine](https://github.com/ralphkrauss/agent-orchestrator/blob/main/docs/orchestration.md) |
| LangGraph and Temporal | LangGraph offers Python graph checkpoints. Temporal offers durable workflow history and a Go SDK backed by the Temporal Service. Each can implement the loop while leaving the goal interface and command adapters to us. [LangGraph persistence](https://docs.langchain.com/oss/python/langgraph/persistence) · [Temporal Go SDK](https://docs.temporal.io/develop/go) |

Start with one foreground process on macOS and Linux, one goal running per workspace, and a fixed loop. Put the Go module, plan, and trial goal under `experimental/agent-goal/`, separate from the skills and installer. Defer a server, parallel workers, configurable workflow graphs, and a database until the local loop has been used on real goals.

## Operator workflow

Use the current Git worktree root as the workspace root, or the current directory outside a Git checkout. An explicit `--workspace <path>` overrides detection. Resolve the root once and use it for the role commands, config, state, and run lock. Goal IDs are unique within that workspace.

```bash
agent-goal register report-export ./report-export.md
agent-goal run report-export
agent-goal status report-export
agent-goal journal report-export

# Continue after the planner asks for a decision.
agent-goal run report-export --note 'CSV is sufficient for this release.'
```

- `register` copies a UTF-8 Markdown goal into the workspace's goal store under a user-chosen ID. Reject empty goals, invalid IDs, and duplicate IDs. Keep the registered text fixed in v1. A changed objective gets a new ID. Ask the author to describe the outcome, completion criteria, and constraints in ordinary Markdown.
- `run` starts a registered goal or resumes it from its saved phase. It prints each role's outcome and where to find the logs. Start with a default of five new rounds per invocation and support `--rounds N`. Finish an already started round before spending that invocation's round budget. A completed goal returns its saved result without invoking agents.
- `status` shows the goal status, current or next role, last outcome, and reason for a pause. If a call is marked in flight after the runner has exited, show it as interrupted. `journal` shows the short history with paths to the detailed records. Both work during execution.

## Roles and transitions

One round starts with a planner decision. The planner reads the goal, current workspace, recent journal entries, and the latest guard findings. Its assignment describes one bounded piece of work, its scope, and how to tell when it is done. The worker performs that assignment and reports observed changes, checks run, and anything it could not finish. The guard checks material claims against the actual workspace and available evidence. It can inspect a diff or rerun a focused check. A short verdict cites what it independently observed and calls out any discrepancy. The CLI checks the shape of the verdict and the validity of local artifact references.

| Phase | Result | Next step |
| --- | --- | --- |
| Planner | `work` with an assignment | Run the worker. |
| Planner | `complete` with criterion-by-criterion evidence | Run the guard in final mode. This also covers a goal that was already satisfied when registered. |
| Planner | `blocked` with a reason | Pause for operator input. |
| Worker | Valid report, including partial work | Run the guard in assignment mode. |
| Assignment guard | `verified` or `needs_work` | Return to the planner with the findings. |
| Final guard | `verified` | Mark the goal complete and record the evidence. |
| Final guard | `needs_work` | Return to the planner with the unmet criteria. |
| Either guard | `blocked` with a reason | Pause for operator input, then return to the planner with that input. |

Use `registered`, `running`, `paused`, and `complete` for goal status. Store the phase and pause reason separately so a goal can resume at the right point. A worker's report can describe incomplete work even when its claims are accurate. Assignment verification means its report matches reality. Final verification means the goal's stated completion criteria are supported by current evidence. If a criterion cannot be checked, record what is missing and continue planning or ask the operator for access or clarification.

In v1, the guard checks after each bounded worker invocation. If that cadence proves too slow, add an opt-in checkpoint to the worker adapter. The worker finishes a safe unit and yields control so the CLI can run the same read-only guard, then sends the findings to the planner. Live inspection of a worker during an invocation can wait until there is a harness that exposes useful progress and supports reliable cancellation.

## Harness integration

Read `agent-goal.json` from the workspace. It maps each role to an executable and argument array, with optional per-role timeouts. Any role can use a different harness or the same wrapper with a different argument. Resolve commands and validate settings on each `run`, then use that configuration for the whole invocation. Use the harness's existing authentication.

```json
{
  "planner": { "command": ["./tools/agent-adapter", "planner"], "timeout_seconds": 300 },
  "worker": { "command": ["./tools/agent-adapter", "worker"], "timeout_seconds": 1200 },
  "guard": { "command": ["./tools/agent-adapter", "guard"], "timeout_seconds": 300 }
}
```

- Start each configured command directly in the workspace with a fresh invocation. Send one versioned JSON request on stdin with the role, goal ID and text, workspace, round and attempt IDs, round directory and attempt filename prefix, journal path, recent summaries, and phase-specific context. The guard also receives its mode and the claims to inspect. Include the current assignment and report on resume. Keep large files out of the request and pass their paths.
- Require one bounded JSON result on stdout and a zero exit status. Save stderr and raw stdout for inspection. Validate required fields, role-specific outcomes, and artifact paths before advancing. Resolve evidence references within the workspace and capture durable copies of essential check output in the attempt directory. A missing evidence file can support `needs_work` when documented as a finding.
- Keep role instructions in the CLI and translation to harness-specific prompts, flags, and outputs in the adapter. Use read-only workspace access for planning and guarding where the harness supports it. The CLI owns state files. The worker edits the task workspace and may write evidence in the shared round directory using its assigned filename prefix.

## Local state and journal

On first registration, create `.agent-goal/` in the resolved workspace root. Before writing any goal data, create `.agent-goal/.gitignore` with a single `*` rule. The rule ignores the store contents, including the ignore file itself. If the file already exists, retain its lines and ensure `*` is the final rule. Keep this initialization idempotent and local to the store.

```text
.agent-goal/
  .gitignore
  run.lock
  report-export/
    goal.md
    state.json
    rounds/
      0001/
        01-planner-request.json
        01-planner-result.json
        02-worker-request.json
        02-worker-result.json
        02-worker-stderr.log
        03-guard-request.json
        03-guard-result.json
        03-guard-evidence.txt
```

`state.json` is the authoritative record. It contains a schema version, goal ID, status, phase, current assignment and result references, next round and attempt numbers, any in-flight call, and a compact journal. Each entry has a round and attempt number, role, time, outcome, one-line summary, and references. Use the same journal for pauses and operator input. Store requests, results, logs, and evidence directly in the numbered round directory with an `<attempt>-<role>-` filename prefix. A guard retry in round `0001` uses `04-guard-`, so the prior attempt's files remain available. Use workspace `tmp/` for staging and test fixtures.

Before starting a command, commit its attempt ID and in-flight phase. After it exits, finish writing the attempt files, then atomically replace `state.json` with the validated result, next phase, and journal entry together. Use a synced staged file, a same-filesystem rename, and sync the destination directory. Publish a new goal only after its definition and initial state have been written. Keeping the cursor and journal together makes it possible to inspect the last committed result without reconciling two logs.

## Stop and recovery behavior

| Situation | Behavior |
| --- | --- |
| Ctrl+C or per-role timeout | Stop the active process group and wait for cleanup. Pause at the saved phase. An interrupted worker requires reconciliation if its result was never committed. |
| Crash after a committed role result | Resume the saved next phase. A saved worker report goes straight to its guard. |
| Worker may have acted but has no committed result | Pause for reconciliation, including after a worker timeout, malformed result, or nonzero exit. The operator checks that the worker has stopped and inspects any effects, then resumes with `agent-goal run <id> --reconcile '<what happened>'`. Give the planner the prior assignment, artifacts, and the operator's account so it can assess the current workspace before proposing work. Preserve partial edits. |
| Planner or guard command fails or returns malformed output | Save the failure and pause. An explicit `run` retries that phase with a new attempt ID. If a command could not even start, use the same retry behavior for any role. |
| Another goal starts in the same workspace | Refuse while the workspace lock is held, or while any previous worker in that workspace still needs reconciliation. An OS-held lock releases when the CLI exits. The saved in-flight record covers cases where a child process could outlive it. |
| Round limit, repeated work, or conflicting findings | Pause at the round limit with the last verdict and next role visible. The operator can inspect the evidence and start another bounded invocation, with a note if needed. |
| Disk full, unreadable state, unsupported schema, or lost goal files | Stop before starting another role and report the path and error. Use the last durable checkpoint when it can be read. Treat any pending worker result as uncertain. Keep its artifacts available for diagnosis. |

Design the first real goal around inspectable local work. For a future goal with external effects, the recovery record needs a way for the operator to identify and check the effect before the planner can safely propose another attempt.

## Build and validate

1. **Goal records and CLI.** Add registration, status, journal, locking, and atomic state publication. Verify that restarting the CLI preserves the goal and its history. Run from a workspace subdirectory and confirm that the store appears at the root and stays out of `git status --untracked-files=all`.
2. **Fixed loop with fake commands.** Implement the transition table, request and result types, and guard modes. Drive a goal through work, a guard finding, replanning, and final verification. Also test a goal whose criteria are already met. Use this same fixture to confirm a worker's output cannot directly complete a goal.
3. **Recovery and logs.** Add timeouts, an explicit round limit, reconciliation, and attempt paths. Exercise interruption before and after each checkpoint, concurrent starts, malformed output, a failed state write, and a worker that edits a file before dying. Verify that committed worker work goes to the guard and uncertain worker work requires operator input.
4. **Real adapter trial.** Configure Codex with the `luna` model for all three roles. In a disposable checkout under the repository's `tmp/`, register the [README skill-link checker goal](trial-goal.md). It breaks a real maintenance task into three independently verifiable assignments. Run with `--rounds 1`, inspect the first worker and guard records, then resume to completion. Confirm the journal shows the three assignments and a final guard verdict. The Codex command and model selection belong in the adapter configuration.

The first release is ready when a fresh process can resume a registered goal, every role outcome is traceable from a short journal entry to its logs, an interrupted worker cannot replay silently, and final completion requires a supported guard verdict. Run `go test ./...` from `experimental/agent-goal/` once the CLI exists and keep the repository's existing Python installation suite passing.
