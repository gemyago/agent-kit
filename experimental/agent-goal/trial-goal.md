# Check the README skill links

Build a small maintenance command in this checkout that catches drift between the skills on disk and the links in the README's `Available skills` section. A maintainer should be able to run it after adding, removing, or renaming a skill.

Use Python 3 and its standard library. Put the command at `experimental/check-skill-links.py` in the trial checkout. Use the current directory as the project root and keep test fixtures under `tmp/`.

## Milestones

Complete the milestones in order, one worker assignment per milestone. Give the guard the paths and commands it needs to check the current milestone before moving to the next one.

1. **List the skills.** `python3 experimental/check-skill-links.py --list` prints one repository-relative path per line, sorted by path. The source of truth is the `skills/gak-*/SKILL.md` files in the checkout. The guard can compare the list with the files on disk.
2. **Check the README.** `python3 experimental/check-skill-links.py` checks the skill bullets in `## Available skills` and exits zero when each discovered skill has one correctly named Markdown link to its `SKILL.md`. It exits nonzero and names the offending skill or link for each missing, stale, duplicate, or misdirected entry. A missing section also fails with a clear message. Ignore links in the rest of the README. The guard can run the check against the actual checkout and against a temporary copy with a changed skill link.
3. **Prove the checks.** Provide `--help` with a short usage example. Run the command against the real checkout and temporary fixtures that cover a correct section, a missing skill, a stale link, a duplicate, a link pointing to the wrong skill, and a missing section. Record the setup, commands, and observed outcomes so the final guard can reproduce them. Leave the repository README and skills as inputs to the check.
