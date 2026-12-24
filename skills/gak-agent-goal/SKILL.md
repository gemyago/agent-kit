---
name: gak-agent-goal
description: "Delegate a sequence of tasks that each need judgment, independent review and possible rework. Use for work like migrating one endpoint at a time, with a final check across the whole set."
---

# Agent Goal

Suppose you need to migrate twelve endpoints without changing their behavior. You could assign the first one, review the diff, send it back if an error response changed, then repeat for the other eleven. Or you can write down the contract once and let Agent Goal manage those decisions.

A planner assigns work. A worker makes the change. A guard checks it in a fresh session and sends findings back to the planner. When the planner thinks the work is done, a fresh guard checks the **whole goal**, including earlier changes that later work might have broken.

Use this when you can describe what counts as a good result and what should stop the work. Fix a single bug directly, script an identical edit across files, and delegate unrelated investigations separately. If each step needs a new decision from the user, keep the conversation going instead.

## Run a workflow

1. [Write the goal](references/goal.md) for someone with no chat history. Settle known decisions now. For choices that might come up later, say when to stop and ask: "If preserving the response requires a public API change, bring me a reproducer."
2. [Set up the runner](references/configuration.md) in the target workspace. Confirm the worker can make the changes and the guard can get the evidence without asking for permission mid-run.
3. [Register and run](references/execution.md). For a new workflow, try one round first. Read the journal: did the planner choose the right unit of work? Did the guard actually check it? If so, resume the same goal.
4. Report the result only after inspecting the saved status and final guard evidence. Say what passed, what remains unverified and where to find the work. If blocked, return the concrete decision or access needed.

A crew manager might ask you to review six compatibility waivers before a release. Run the review one waiver at a time, check the six decisions for consistency, then return the evidence and any conflicts to the manager. Leave the rest of the release with them; you don't need another crew.
