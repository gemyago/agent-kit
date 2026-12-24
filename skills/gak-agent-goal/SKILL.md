---
name: gak-agent-goal
description: "Use Agent Goal for a bounded, repeatable workflow whose iterations need judgment and independent verification. Not for small direct fixes, mechanical batches, independent one-off tasks, or work needing frequent decisions."
---

# Agent Goal

Agent Goal is a command-line runner that takes a written workflow and coordinates agents to carry it out and check each step, so you don't have to manage their turns.

## Decide whether to hand over the loop

- Fix a single typo directly; script a mechanical rename across a known file list.
- Delegate independent one-off investigations separately. Keep ambiguous or interactive work with the operator or manager until decisions are made.
- Use Agent Goal when the steps or ordered milestones, scope, evidence per assignment, and final acceptance are clear, but each iteration needs judgment. For example, migrate endpoints one at a time, verifying behavior before moving on. Hand over the loop only if it can run without frequent intervention.

A crew manager might coordinate a broader release and authorize one worker to operate Agent Goal for the endpoint migration. The worker runs only that sequence and returns evidence and blockers to the manager, without forming a second crew or taking over the release.

## What the runner does

Each role attempt gets a fresh session. The planner chooses an assignment, the worker does it, and the guard checks it. The guard's findings inform the next planning round. When the planner proposes completion, a final guard independently checks the entire registered goal. The runner enforces the role cycle, but the agents interpret the Markdown; it is not a deterministic schedule. Saved state, journal entries, and evidence make the work resumable.

## Operate the goal

1. Write a standalone [Markdown goal](references/goal.md) with the inventory, iteration order, checks, stop conditions, and whole-goal acceptance. Resolve missing decisions before registering it.
2. Prepare a trusted workspace and launcher using [runner configuration](references/configuration.md). Use the normal ACP invocation with caller-configured defaults. Verify the guard's access to required checks and evidence, the worker's ability to make required writes, and any required permission boundaries separately. `check` requests a no-tool reply; it does not disable tools or prove access or isolation.
3. [Register and run](references/execution.md) with an explicit workspace. Use foreground execution unless durable background execution and notification back to the originating session are both supported. Inspect status and journal after each invocation, even if it exits successfully.
4. Resolve pauses before resuming. Use `--note` for new context; when worker effects are uncertain, inspect partial edits and attempt logs before using `--reconcile` when required. Do not assume interrupted work was undone.
5. Report completion only when persisted status is `complete` and the final guard's evidence covers the whole goal. Report the verdict, checks, evidence, and remaining blockers or limits; a planner claim, process exit, or notification is not proof.
