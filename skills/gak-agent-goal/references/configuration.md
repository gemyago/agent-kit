# Runner configuration

Installing the skill does not install the runner or an ACP launcher. Use a trusted runner binary, or build one from a local agent-kit checkout containing `experimental/agent-goal`. The source build requires Go 1.27 or newer; automatic toolchain selection is sufficient. Set `checkout` to the absolute path of that checkout:

```sh
go -C "$checkout/experimental/agent-goal" version
mkdir -p "$checkout/tmp"
go -C "$checkout/experimental/agent-goal" build -o "$checkout/tmp/agent-goal" .
```

Use that binary's absolute path in place of `agent-goal` below and in [execution](execution.md).

Run `agent-goal setup --workspace <path>` for the target workspace. Run and check use only `.agent-goal/agent-goal.json`. Setup creates a draft there when absent and preserves it when present. A root `agent-goal.json` is left untouched. Setup does not launch ACP or modify goal records. Have the operator review the launcher command and role settings, then run `agent-goal check --workspace <path>` before registering or running a goal. Setup and check take no goal ID.

The draft uses one shared ACP v1 launcher over stdio in `agent.acp`. Use the launcher's normal ACP argument array, with an absolute executable path if it is not on `PATH`. Leave features and permissions at the caller's configured defaults unless the intended workspace calls for deliberate restrictions. Use only trusted launchers and workspaces. Authentication and permission controls belong to the launcher. Configure and verify any required boundaries separately; Agent Goal cancels interactive permission requests but cannot prevent actions the launcher authorizes without asking.

Keep `mode`, `model`, `reasoning_effort`, and `timeout_seconds` on each role. The draft's planner and guard use `read-only` and the worker uses `workspace-write`. These are examples for the draft launcher, not a runner-enforced permission policy. Change the mode names to match the selected launcher or leave them empty to use its defaults. Model and reasoning effort are empty in the draft, and each role timeout is 900 seconds.

Check exercises launcher startup, authentication, settings, and a minimal model reply for each role. It asks the model not to use tools; that does not disable tool use, prevent startup side effects, or verify isolation. Check prints launcher start and ready messages, including elapsed initialization time, to stderr for each launcher process it actually starts. Passing role results stay on stdout, and failures identify the role and stage.

Nonempty `mode`, `model`, and `reasoning_effort` values must match choices advertised by the launcher. Empty values leave the launcher in control. Mode selection can change the selected model and available reasoning levels. If selecting a mode changes an explicitly requested model or effort, the runner tries once to restore the changed settings, model before effort. An unavailable setting or a combination that does not stay in effect stops the attempt before prompting. Unsupported role-level launcher settings are rejected before ACP starts; configuration uses only the shared `agent.acp` field.

The runner opens a fresh session for each attempt and reuses the launcher when sessions can be closed. When session close is unavailable, `check` starts a new launcher after two sessions. A goal run instead pauses before prompting on a third attempt on that connection; resuming starts a new launcher. Failed attempts also invalidate the connection.

Logs can contain sensitive workspace content. Inspect journal attempt logs when reviewing authentication, option, permission, and interrupted-turn failures.
