# Runner configuration

Installing the skill does not install the runner or an ACP launcher. Use a trusted runner binary, or build one from a local agent-kit checkout containing `experimental/agent-goal`. The source build requires Go 1.27 or newer; automatic toolchain selection is sufficient. Set `checkout` to the absolute path of that checkout:

```sh
go -C "$checkout/experimental/agent-goal" version
mkdir -p "$checkout/tmp"
go -C "$checkout/experimental/agent-goal" build -o "$checkout/tmp/agent-goal" .
```

Use that binary's absolute path in place of `agent-goal` below and in [execution](execution.md).

Run `agent-goal setup --workspace <path>` for the target workspace. Run and check use only `.agent-goal/agent-goal.json`. Setup creates a draft there when absent and preserves it when present. A root `agent-goal.json` is left untouched. Setup does not launch ACP or modify goal records. Have the operator review the launcher command and role settings, then run `agent-goal check --workspace <path>` before registering or running a goal. Setup and check take no goal ID.

The draft uses one shared ACP v1 launcher over stdio in `agent.acp`. Use the launcher's normal ACP argument array, with an absolute executable path if it is not on `PATH`. Use only trusted launchers and workspaces. Authentication and permission controls belong to the launcher; the caller configures them. Agent Goal cancels interactive permission requests but cannot prevent actions the launcher authorizes without asking.

Each role has `model`, `reasoning_effort`, and `timeout_seconds` settings. Model and effort are empty in the draft, and each timeout is 900 seconds. All roles start with the launcher's session defaults. Omit or leave model and effort empty to leave those choices to the launcher. Nonempty values must match advertised choices. The runner applies the model first, then uses the refreshed choices to apply the effort. It verifies that all requested choices remain in effect and stops before prompting if any choice is unavailable, refused, or not effective. Roles cannot override the shared launcher.

Check exercises launcher startup, authentication, settings, and a minimal model reply for each role. It asks the model not to use tools; that does not disable tool use or prevent startup side effects. Check prints launcher start and ready messages, including elapsed initialization time, to stderr for each launcher process it actually starts. Passing role results stay on stdout, and failures identify the role and stage.

A passing check does not verify access or isolation. The planner and guard receive read-only instructions, not enforced isolation. The runner does not impose a role-specific permission split. Verify any required permission boundaries separately. Before registering, confirm under the actual noninteractive launcher settings that the guard can read required evidence and run required checks and, separately, that the worker can make required writes.

The runner opens a fresh session for each attempt and reuses the launcher when sessions can be closed. When session close is unavailable, `check` starts a new launcher after two sessions. A goal run instead pauses before prompting on a third attempt on that connection; resuming starts a new launcher. Failed attempts also invalidate the connection.

Logs can contain sensitive workspace content. Inspect journal attempt logs when reviewing authentication, option, permission, and interrupted-turn failures.
