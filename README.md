# agent-kit

Gemyago's skills for AI and agentic workflows. The project is experimental and may change without notice.

## Available skills

- [gak-agent-goal](skills/gak-agent-goal/SKILL.md): Hand off a sequence of changes, have each one checked independently, and resume where you left off.
- [gak-crew-manager](skills/gak-crew-manager/SKILL.md): Coordinate workers through assignments, handoffs, and verification.
- [gak-crew-explore](skills/gak-crew-explore/SKILL.md): Explore a task and prepare a brief for the crew manager.
- [gak-crew-compact](skills/gak-crew-compact/SKILL.md): Compact a crew task into a snapshot and continue in a new manager session.
- [gak-checkpoint](skills/gak-checkpoint/SKILL.md): Preserve useful conversation context through checkpoints and forks.

## Installation

Use the skills CLI from your project, or add `--global` for a personal install:

```bash
npx skills add gemyago/agent-kit
npx skills add gemyago/agent-kit --global
```

Alternatively, use the Bash installer:

```bash
# Project install
curl -fsSL https://raw.githubusercontent.com/gemyago/agent-kit/main/install.sh | bash -s -- --target "$PWD"

# Global install
curl -fsSL https://raw.githubusercontent.com/gemyago/agent-kit/main/install.sh | bash -s -- --global
```

If you already installed with Bash, use the command below. The `--pull` flag is
optional and gets the latest version first:

```bash
bash ~/.gemyago-agent-kit/install.sh --global --pull
```

Crew settings live in `~/.gemyago-agent-kit/crew-manager.yaml`. The Bash installer
initializes this file without overwriting existing settings. For a CLI-only
install, create it from [crew-manager.yaml.template](crew-manager.yaml.template).
