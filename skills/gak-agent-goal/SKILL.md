---
name: gak-agent-goal
description: "Prepare and run verifiable goals with the Agent Goal runner."
---

# Agent Goal

Use this skill to turn an agreed plan or handoff into a goal another agent can execute and a guard can verify. The runner coordinates a planner, worker, and guard in rounds and records their results. The planner converts the goal and its milestones into assignments; the worker performs an assignment and reports edits and checks; the guard checks the assignment and, at completion, the full goal criteria. Review the guard's verdict and evidence yourself.

1. Agree on the outcome, scope, constraints, ordered milestones and reproducible acceptance checks. Use the [goal guide](references/goal.md) to write a Markdown goal. Resolve missing decisions before registration.
2. Install or configure the runner separately from this skill. Go 1.27 or newer is required for the source launch paths; check the effective version with `go -C <agent-kit-checkout>/experimental/agent-goal version` for a local checkout. Automatic toolchain selection is sufficient.
3. Set `RUNNER` to a shell function or substitute the invocation below in each command. For a local checkout use `go -C <agent-kit-checkout>/experimental/agent-goal run .`. For remote use `go run github.com/gemyago/agent-kit/experimental/agent-goal@<published-ref>`. The placeholder must be replaced with a confirmed published version or commit containing the nested module; no suitable published ref is currently confirmed. Check the effective Go toolchain for the remote invocation too. Choose the runner and target workspace before setup. The runner reads only `.agent-goal/agent-goal.json`. Setup creates a draft when that nested file is absent and preserves it when it already exists; it leaves any root `agent-goal.json` untouched. The editable draft uses one shared launcher in `agent.acp`, with `mode`, `model`, `reasoning_effort`, and `timeout_seconds` for each role. Planner and guard default to `read-only`, worker to `workspace-write`, model and effort are empty, and each timeout is 900 seconds. Ask the user to review the launcher command and role settings, then use the [configuration reference](references/configuration.md) and run `check` to verify launcher startup, authentication, settings, and a reply before running a goal. Permission boundaries must be configured and verified separately with the launcher's own controls.
4. From any directory, pass the target project explicitly in every command (replace `agent-goal` below with the chosen invocation):

   ```sh
   agent-goal setup --workspace /absolute/path/to/project
   agent-goal check --workspace /absolute/path/to/project
   agent-goal register my-goal /absolute/path/to/goal.md --workspace /absolute/path/to/project
   agent-goal run my-goal --workspace /absolute/path/to/project --rounds 1
   agent-goal status my-goal --workspace /absolute/path/to/project
   agent-goal journal my-goal --workspace /absolute/path/to/project
   agent-goal run my-goal --workspace /absolute/path/to/project
   ```

   Setup takes no goal ID and reports whether it created a draft or found the nested config already in place. Check takes no goal ID and makes no goal journal changes. It checks each configured role with a minimal reply and writes launcher start and ready progress, including elapsed initialization time, to stderr. Passing role results stay on stdout. It tests launcher startup, authentication, role settings, and a model reply; it does not verify permission boundaries.

5. Inspect status and journal after each run. Resume with the last command as needed. If a worker outcome is uncertain, inspect possible partial edits and the role logs before resuming with `--reconcile 'what happened'`. Do not assume interrupted work had no effects.

   A harness may use `run --on-exit <executable>` only when it supports both a durable background run and a documented notification that resumes the originating agent. Start the run in that background mode and yield immediately. On the notification, inspect status and journal before reporting completion or resuming; the notification is a wake-up signal, not the run result. The executable runs directly once for an accepted run, after state and log writes and lock release, for completion, orderly pause or failure. It receives `AGENT_GOAL_ID`, absolute `AGENT_GOAL_WORKSPACE`, and `AGENT_GOAL_OUTCOME` (`complete`, `paused` or `failed`). An invocation error may coexist with a complete persisted goal. Hook errors are reported separately and do not replace the run outcome. A hard kill, intake rejection, or failure to resolve an absolute workspace can prevent delivery. Use foreground execution when durable background execution or origin-resuming notification is unavailable.
6. Report the final guard verdict, its evidence, checks performed, and any unresolved limitations. A planner's completion claim alone is not final verification.
