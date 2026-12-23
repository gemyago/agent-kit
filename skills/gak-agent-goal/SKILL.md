---
name: gak-agent-goal
description: "Prepare and run verifiable goals with the Agent Goal runner."
---

# Agent Goal

Use this skill to turn an agreed plan or handoff into a goal another agent can execute and a guard can verify. The runner coordinates a planner, worker, and guard in rounds and records their results. The planner converts the goal and its milestones into assignments; the worker performs an assignment and reports edits and checks; the guard checks the assignment and, at completion, the full goal criteria. Review the guard's verdict and evidence yourself.

1. Agree on the outcome, scope, constraints, ordered milestones and reproducible acceptance checks. Use the [goal guide](references/goal.md) to write a Markdown goal. Resolve missing decisions before registration.
2. Install or configure the runner separately from this skill. Go 1.27 or newer is required for the source launch paths; check the effective version with `go -C <agent-kit-checkout>/experimental/agent-goal version` for a local checkout. Automatic toolchain selection is sufficient. Set up `agent-goal.json` in the target workspace using the [configuration guide](references/configuration.md). The operator supplies launcher authentication and permissions.
3. Set `RUNNER` to a shell function or substitute the invocation below in each command. For a local checkout use `go -C <agent-kit-checkout>/experimental/agent-goal run .`. For remote use `go run github.com/gemyago/agent-kit/experimental/agent-goal@<published-ref>`. The placeholder must be replaced with a confirmed published version or commit containing the nested module; no suitable published ref is currently confirmed. Check the effective Go toolchain for the remote invocation too.
4. From any directory, pass the target project explicitly in every command (replace `agent-goal` below with the chosen invocation):

   ```sh
   agent-goal register my-goal /absolute/path/to/goal.md --workspace /absolute/path/to/project
   agent-goal run my-goal --workspace /absolute/path/to/project --rounds 1
   agent-goal status my-goal --workspace /absolute/path/to/project
   agent-goal journal my-goal --workspace /absolute/path/to/project
   agent-goal run my-goal --workspace /absolute/path/to/project
   ```

5. Inspect status and journal after each run. Resume with the last command as needed. If a worker outcome is uncertain, inspect possible partial edits and the role logs before resuming with `--reconcile 'what happened'`. Do not assume interrupted work had no effects.
6. Report the final guard verdict, its evidence, checks performed, and any unresolved limitations. A planner's completion claim alone is not final verification.
