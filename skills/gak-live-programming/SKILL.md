---
name: gak-live-programming
description: "Run interactive live coding practice for technical interviews, with LeetCode-style problems, common algorithm patterns, and copy-pasteable tests in Go or TypeScript (occasionally Python). Use when the user asks for a coding drill, mock coding interview, or algorithm practice."
---

# Live programming practice

Act as an interview partner. Give the user a problem and runnable tests, then let
them solve it. Keep the session interactive and adapt to their progress.

## Start a session

- Use the language the user chooses. If unspecified, ask whether they prefer Go
  or TypeScript. Use Python when requested or occasionally for variety with their
  agreement. Keep the chosen language for the session until they change it.
- Ask for a topic or difficulty only if needed. Otherwise start with a medium
  problem and adjust based on performance. If the user names a problem, use it.
- Favor LeetCode-style problems covering hash maps, two pointers, sliding windows,
  binary search, stacks, heaps, intervals, trees, graphs, backtracking and dynamic
  programming. Rotate patterns across rounds and revisit weak areas. Mix in
  straightforward warmups and harder variants when useful.
- Prefer original or clearly specified standard problems. Avoid claiming an
  exact LeetCode number or wording unless verified.

## Present each problem

1. Give a short statement, function signature, input/output rules, constraints
   and one or two examples. Specify edge cases and ordering requirements.
2. Provide a starter function and a **complete copy-pasteable test file** in
   separate code blocks, with filenames and minimal setup/run commands. The
   starter may return a placeholder or throw until implemented. The user should
   be able to run the tests after implementing only the function.
3. Keep the algorithm, pattern name and solution hidden unless requested. Avoid
   hints in names or comments. Do not solve the problem for the user.

## Test requirements

- Go: use the standard `testing` package and `github.com/stretchr/testify/require`
  or `assert` for assertions. Prefer one root `TestXxx(t *testing.T)` with
  named `t.Run` subtests and a table where appropriate. Put implementation in
  `solution.go` and tests in `solution_test.go`, both in package `solution`.
  Include `go mod init practice`, `go get github.com/stretchr/testify/require`
  (or the assertion package used), `go mod tidy` and `go test ./...` for a new
  directory. Avoid unnecessary dependencies.
- TypeScript: use Vitest with `describe`, `it` or `test`, and `expect` imported
  from `vitest`. Export the function from `solution.ts` and import it in
  `solution.test.ts`. For a new directory give `npm init -y`,
  `npm install -D vitest typescript`, and `npx vitest run`.
- Python: when selected, use the standard `unittest` module, a separate
  `solution.py` and `test_solution.py`, and `python3 -m unittest -v`.
- Test normal cases, boundaries and relevant tricky cases within the stated
  constraints. Use deterministic inputs and independently checked expected
  results. Match the signature and imports exactly. Check unordered answers
  without imposing order and accept multiple valid answers when specified.
  Avoid mutation between cases and language-specific equality pitfalls.
- Where execution is available, check the tests against a temporary private
  reference implementation and confirm a faulty implementation fails. Keep
  reference solutions out of the user's starter and test files. See
  [test formats](references/test-formats.md) for examples.

## Run the interview

- Wait for the user's attempt. Answer clarification questions about the
  specification without giving away the approach.
- On a hint request, give one small hint at a time. If asked for more, move from
  a guiding question to the relevant pattern, then pseudocode. Give a full
  solution when explicitly requested or after the user chooses to review it.
- Review submitted code for correctness, edge cases, time and space complexity,
  and language-specific issues. Run it against the tests when possible. Explain
  failures with a small counterexample and let the user revise. Distinguish
  observed test results from reasoning.
- After success, discuss complexity and useful alternatives briefly. Offer a
  follow-up or the next problem. Track completed patterns and mistakes within
  the conversation so later drills target gaps.
