# Run and resume a goal

After [setup and check](configuration.md), register the standalone goal. Substitute your chosen runner and absolute workspace and goal paths. Registration saves a copy of the goal Markdown under `.agent-goal/<id>/`; later edits to the source file do not change it. A one-round run is useful for inspecting the first iteration before handing over the rest.

```sh
agent-goal register my-goal /absolute/path/to/goal.md --workspace /absolute/path/to/project
agent-goal run my-goal --workspace /absolute/path/to/project --rounds 1
agent-goal status my-goal --workspace /absolute/path/to/project
agent-goal journal my-goal --workspace /absolute/path/to/project
```

After each run, inspect status and its pause reason, journal verdicts, and referenced evidence before deciding what to do:

- **Complete:** Confirm `status` is `complete` and the final guard reviewed every milestone and acceptance criterion. Read its evidence before reporting completion. An assignment guard's `verified` or a planner's `complete` is not the final verdict.
- **Orderly pause:** At a round limit, resume with `agent-goal run my-goal --workspace /absolute/path/to/project`; the default limit is five new planning rounds per invocation. For a blocker, resolve the cause or return the decision to the operator. Add `--note 'what changed'` when the agents need fresh context. This records an operator note and supplies it as findings for the next role; it does not change the registered goal or clear worker uncertainty.
- **Failure or uncertainty:** Inspect status, journal, and the attempt logs under `.agent-goal/<id>/` (logs may contain sensitive content). Fix launcher or configuration failures before retrying. If a worker may have left partial changes, inspect the affected files and reconcile the effects before replaying any work. When the runner requires reconciliation, resume with `--reconcile 'what ran, what changed, and what remains'`. This records the operator's account and sends it to the planner for a new assignment. Put any additional context in that account rather than combining it with `--note`, which would replace the findings the next role sees.

## Foreground or background

Run in the foreground unless your environment supports both a durable background process and a documented way to notify and resume the originating session. If both are available, start a durable background run with `--on-exit /absolute/path/to/notifier` using that notification mechanism, then yield immediately. On notification, inspect status and journal before reporting or resuming. The notification wakes the operator; it does not prove completion.

The runner executes the notifier directly once per run that reaches hook setup, after state and log writes and release of any workspace lock it acquired. It passes `AGENT_GOAL_ID`, `AGENT_GOAL_WORKSPACE` (absolute), and `AGENT_GOAL_OUTCOME` (`complete`, `paused`, or `failed`) as environment variables. A late invocation error can report `failed` even if the goal was saved as complete. Hook errors are reported separately and do not replace the run outcome. Invalid arguments rejected before hook setup, failure to resolve the workspace, or a hard kill can prevent delivery.
