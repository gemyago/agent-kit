# Separate worker chats

Use harness tools or skills to run separate worker
chats or sessions and receive their handoffs, while keeping crew-manager's task
files, profiles, and verification rules. Apply the title, read-status, and
archive/close rules below only when supported and not managed by the harness.

## Before launch

Check the harness-specific skills and capabilities before choosing how to
launch a worker.

- Use a separate harness specific child chat when supported, otherwise use regular chats as workers
- Prefer the harness's built-in completion notification. Record the completion
  route before launching the child.
- Check how the finished chat will be closed or archived. If direct cleanup is
  unavailable, choose a managed child chat with automatic expiration or idle
  cleanup when supported. Verify that it closes or archives the chat itself.
- Use harness waiting mechanism only if worker can not notify or nudge completion

## Titles and assignments

Use one base title for the manager and children. The manager replaces its status
prefix before yielding:

| Prefix | Meaning | Read status |
| --- | --- | --- |
| `[working]` | Work can continue without user input. | The newly assigned child clears it after delegation. |
| `[needs you]` | User action is required. | Unread. |
| `[done]` | Work and required verification are complete. | Unread. |

Name children `[child] <base title> - <invocationId padded to four digits>`.
The manager sets each child's title when creating the chat if supported;
otherwise, rename it immediately after creation. Confirm the title was applied
before yielding. Do not rely on the worker to rename itself.
If the base changes, update all task chats and preserve their prefixes and IDs.

Create a fresh chat per assignment and always for independent verification.
Reuse it for corrections to that assignment, reopening or unarchiving it before
a follow-up. Use the intended project and checkout, confirm access to the shared
files, and do not create a worktree merely because the chat is separate.

Include the manager ID and host, the notes path, and completion route. When the
harness requires authorization, include a reference to the original human
authorization and have workers verify it before messaging the manager. Include
the delegation turn ID when available and assign one child to clear it.

## Handoff

The worker writes its notes, sends one notice with the slug, invocation ID,
status, and notes path, then finishes. Include the worker turn ID when available.
A blocker notice states the required decision or action. Do not wait for the
parent's reply or completion after handoff.

When a callback is available, the manager yields after delegation once no
independent work remains and resumes on the notice. Read the notes and update
the journal. Ignore duplicate notices. Do not reread the worker's transcript
for the handoff.

If callbacks are unavailable, arrange a completion wait or user-mediated handoff
before delegation. Do not substitute progress polling or promise automatic resumption.

## Read status and archiving

Turn completion can make a chat unread again. Wait for the relevant turn to finish.
Immediately before a read or archive update, check that no newer turn is active
or completed.

- At startup, the assigned child waits for its parent's delegation turn to finish. Confirm it is still the latest turn and the title starts with `[working]`, then mark the parent read and begin work.
- As soon as a child is no longer needed, verify its handoff turn is complete and still the latest, then mark it read and archive or close it. Check each child before the final report.

Use completion events or bounded waits for those specific turns, not fixed sleeps
or progress polling. The child never waits for the parent after sending its
handoff, so these waits cannot form a circular dependency. If tools or
matching-turn evidence are missing, skip that update and continue the assignment.
Do the same if authorization required by the harness is missing. Never clear a
parent marked `[needs you]` or `[done]`.
