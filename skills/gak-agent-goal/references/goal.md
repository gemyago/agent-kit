# Write a goal the guard can check

Each agent starts in a fresh session. Write down the decisions you already made, not the conversation that led to them. The runner passes your Markdown to the agents; it doesn't parse the milestones into a schedule.

For example, "migrate the account endpoints and run the tests" leaves the planner guessing which endpoints count. It also lets the guard accept passing tests that never exercise authorization. Give both agents the missing information:

```markdown
# Move account reads to AccountReader

Use the existing AccountReader. Preserve the response body, status code and
access rules of each handler. Change only these handlers and their matching
tests. Other callers still use the old helper, so leave it in place.

Work in this order, one handler per assignment:
1. api/account.py         - python -m pytest tests/api/test_account.py -q
2. api/account_limits.py  - python -m pytest tests/api/test_account_limits.py -q
3. api/account_history.py - python -m pytest tests/api/test_account_history.py -q

For each handler, report changed paths and the test result. Before moving on,
the guard must inspect the reader call and verify three cases against the
old behavior: an authorized read, an unauthorized read and a missing account.
Add missing coverage. Fix failures and recheck the same handler. If the reader
cannot preserve a contract, stop with a reproducer and the decision needed.

After all three pass, propose completion. The final guard must run the three
test files together, confirm all three handlers use AccountReader instead of
the old helper, and check that the diff stays within the six named files.
```

For your project, substitute the actual paths, commands and expected results. Keep the last check distinct from the per-item checks: what could still be wrong even if each individual change passed? Make that the final guard's job, not another worker assignment.
