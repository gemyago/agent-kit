# Register, run and resume

After [setup and check](configuration.md), give the goal a new ID. Registration saves a copy of the Markdown in `.agent-goal/<id>/goal.md`. Editing the source file later won't change that copy.

```sh
workspace=/absolute/path/to/project
agent-goal register accounts /absolute/path/to/goal.md --workspace "$workspace"
agent-goal run accounts --workspace "$workspace" --rounds 1
agent-goal status accounts --workspace "$workspace"
agent-goal journal accounts --workspace "$workspace"
```

`--rounds 1` lets the planner start one round. If either guard returns `needs_work`, the findings go back to the planner for another round, subject to the round limit. After **each** run, read `status`, the latest journal entries and the results they point to. A zero exit code can mean the goal paused.

## Decide what to do next

- **Round limit reached:** If the evidence looks right, run `agent-goal run accounts --workspace "$workspace"` again. This resumes saved work and allows five new planning rounds by default. Don't register again.
- **Blocked:** Read the reason. If a guard couldn't run a test, resolve access or return the blocker; don't treat it as a test pass. To pass new information to the next agent, add `--note 'how to run the approved check'` to the resume command. A note doesn't change the goal.
- **Interrupted or failed:** Check that the previous run has stopped. Inspect the affected files and the attempt logs linked from the journal before retrying. Logs can contain sensitive data. Fix any launcher failure. If the runner requires worker reconciliation, use `--reconcile` as below.
- **Complete:** Look for the final guard's `verified` result after the planner proposed completion. Compare its evidence with the registered goal. If a criterion is missing or contradicted by the files, report the discrepancy rather than claiming success.

For example, after confirming that an interrupted worker edited a handler but didn't run the tests:

```sh
agent-goal run accounts --workspace "$workspace" \
  --reconcile 'api/account.py uses AccountReader. Tests were not run. Verify this handler before advancing.'
```

Reconciliation records what happened and returns control to the planner. Include all new context there. Adding `--note` to the same command would replace the findings the planner sees.

## Background runs

Run in the foreground unless you have both a durable background process and a notification that resumes the originating session. If you have both, start the background run with `--on-exit /absolute/path/to/notifier`, yield immediately, then inspect status and journal on notification.

The runner invokes the executable directly once after an accepted run, after saving state and logs and releasing any workspace lock it acquired. It supplies `AGENT_GOAL_ID`, `AGENT_GOAL_WORKSPACE` (absolute) and `AGENT_GOAL_OUTCOME` (`complete`, `paused` or `failed`). A late error can produce `failed` even after the saved goal reached `complete`. Notifier errors are reported separately. Rejected arguments, an unresolved workspace or a hard kill can prevent delivery.
