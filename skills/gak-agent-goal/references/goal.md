# Writing a goal

Turn the agreed plan or handoff into an independent Markdown document. Include decisions and paths the next agent needs, rather than relying on conversation history. The planner uses milestones to make assignments; acceptance checks give the guard independent evidence for the entire outcome.

## Template

```markdown
# Goal: <name>
Outcome: <observable result>
Scope: <files or areas in scope>
Constraints: <limits and preserved behavior>
Milestones:
1. <first deliverable>
2. <next deliverable>
Acceptance checks:
- <reproducible command and expected result>
- <observable criterion and how to inspect it>
```

## Example

```markdown
# Goal: Document the local setup
Outcome: A new contributor can install and run the project locally.
Scope: Update docs/setup.md only.
Constraints: Do not change runtime code or require network access for the check.
Milestones:
1. Document prerequisites and installation.
2. Document how to run and check the project.
Acceptance checks:
- Run `test -s docs/setup.md` and expect exit status 0.
- Read docs/setup.md and confirm it names prerequisites, installation, run and check commands.
```
