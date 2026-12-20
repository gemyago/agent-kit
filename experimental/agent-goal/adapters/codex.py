#!/usr/bin/env python3
"""Translate an agent-goal role request into a noninteractive Codex invocation."""
import argparse
import json
import subprocess
import sys


ROLE_INSTRUCTIONS = {
    "planner": (
        "Choose outcome work with an assignment object describing the task, "
        "scope and acceptance criteria, complete with evidence of each goal "
        "criterion, or blocked with a reason."
    ),
    "worker": (
        "Perform the assignment within scope. Use outcome reported, "
        "with a summary of changes, checks and any incomplete work. "
        "Include any artifact paths in artifacts."
    ),
    "guard": (
        "Independently inspect the workspace and evidence for the given mode. "
        "Use outcome verified, needs_work, or blocked. Include summary, evidence "
        "and artifact paths in artifacts when applicable, and reason if blocked."
    ),
}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--model", required=True)
    parser.add_argument("role", choices=("planner", "worker", "guard"))
    args = parser.parse_args()
    try:
        request = json.load(sys.stdin)
        if not isinstance(request, dict):
            raise ValueError("request must be an object")
        if request.get("role", args.role) != args.role:
            raise ValueError("role does not match request")
        workspace = request["workspace"]
        if not isinstance(workspace, str) or not workspace:
            raise ValueError("workspace must be a path")
        prompt = (
           "Execute the role described in the following agent-goal request. "
           "Follow the goal and role context below. Return only a JSON object, "
           "without Markdown fences. Use outcome and summary fields. " +
            ROLE_INSTRUCTIONS[args.role] + "\n\n"
            + json.dumps(request, ensure_ascii=False)
        )
        sandbox = "workspace-write" if args.role == "worker" else "read-only"
        command = [
           "codex", "exec", "--ephemeral", "--color", "never",
           "--model", args.model, "--sandbox", sandbox, "--cd", workspace, "-",
        ]
        # In non-JSON mode Codex writes the final message to stdout and
        # diagnostics to stderr. Keep stderr connected to the caller.
        result = subprocess.run(command, input=prompt, text=True, stdout=subprocess.PIPE)
        if result.returncode:
            return 1
        value = json.loads(result.stdout)
        if not isinstance(value, dict):
            raise ValueError("Codex result must be an object")
        print(json.dumps(value, ensure_ascii=False))
        return 0
    except (OSError, ValueError, KeyError) as error:
        print(f"codex adapter: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
