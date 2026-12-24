# Writing a workflow goal

Write the agreed workflow as standalone Markdown. Include decisions, workspace paths, and inputs rather than relying on conversation history. If the inventory, scope, or acceptance is still unclear, settle it before registering the goal.

- **Outcome and scope:** Name the observable result, the input inventory, what may change, and what must stay the same.
- **Milestones and iteration:** Define the unit of work, its order, and the evidence each assignment must produce. Milestones organize work; they are not proof of success.
- **Failure and stop conditions:** Say what to repair and recheck, when not to advance, and what requires an operator decision. Do not silently skip items.
- **Whole-goal acceptance:** Give reproducible checks, expected results, and any direct inspection needed across the entire inventory. This is what the final guard must verify independently.

Before registering, confirm the guard can run the required commands and read the required evidence in the target workspace with the configured noninteractive permissions. Separately confirm the worker can make any required writes. A passing launcher `check` does not prove any of this. If a guard check is unavailable, specify a feasible alternative the guard can verify independently against the same criterion. If there is no equivalent check or the worker cannot make a required write, report the blocker instead of registering, weakening acceptance, or widening permissions.

This is guidance for the planner, worker, and guard, not a script. Do not encode each role turn or invent runner syntax.

## Example: migrate three endpoints

The paths and test commands below are for an example project. Use the actual inventory and checks in your workspace.

```markdown
# Goal: Move account reads to the typed reader

Outcome: The three account read endpoints use the existing `AccountReader`, with no response or authorization changes.

Scope: In order, migrate `api/account.py`, `api/account_limits.py`, and `api/account_history.py`. Update only those handlers and their matching tests under `tests/api/`. Leave the old helper in place for out-of-scope callers. Do not change routes, schemas, or authorization rules.

Milestones and checks:
1. Migrate the account endpoint and pass `python -m pytest tests/api/test_account.py -q`.
2. Migrate account limits and pass `python -m pytest tests/api/test_account_limits.py -q`.
3. Migrate account history and pass `python -m pytest tests/api/test_account_history.py -q`.

Assign one endpoint at a time. Report changed paths and the command and result. For each endpoint, the guard checks the reader call and verifies response shape and values on success, rejection for unauthorized callers, and not-found for an authorized caller requesting a missing account.

Do not advance while an endpoint fails verification. Fix in-scope failures and recheck the same endpoint. If the typed reader cannot preserve a contract without an out-of-scope change, stop and report the endpoint, reproduction, and decision needed; do not skip it.

Once all three endpoints are verified, propose completion so the final guard can check the whole goal. Do not add a handoff milestone.

Whole-goal acceptance:
- Run `python -m pytest tests/api/test_account.py tests/api/test_account_limits.py tests/api/test_account_history.py -q`; all pass together and cover the three cases above on each endpoint.
- Inspect all three handlers: each uses `AccountReader`, none calls the old helper, and the diff is limited to the scoped handlers and tests.
```
