# Use Specter with a coding assistant

Ask the assistant to assess a workspace, set up a runner, change a requirement
or verify one criterion. To try it without writes, ask "Assess this Specter
workspace. Cite the test command and tell me what evidence is missing.
Do not run project scripts or change files."

The [portable skill](../skills/specter/SKILL.md) is version 1.0.0. Use the
skills/specter directory under specter/ in a reviewed Hanalyx/specter checkout.
Record the source commit with `git rev-parse HEAD`. This guide targets Specter 0.17.0.
For older versions, check each command in local help. Specter 0.16.2
requires JUnit for Jest and misses policy changes in spec diffs.
Installing the skill does not install Specter or change the test runner.

## Choose one location

| Native host | In the application | For the current user |
|---|---|---|
| [Codex](https://developers.openai.com/codex/skills/) | .agents/skills/specter | ~/.agents/skills/specter |
| [Claude Code](https://code.claude.com/docs/en/skills) | .claude/skills/specter | ~/.claude/skills/specter |

Fresh discovery tests used Codex CLI 0.178.0 and Claude Code 2.1.353 in isolated
homes at both scopes. Enable the chosen settings source. A project-only
Claude Code session did not see a user installation.

Use one scope per host to avoid duplicate names. Check team guidance before
adding project files. Existing AGENTS.md and CLAUDE.md still apply.
`specter init --ai` writes instructions. It does not install a native skill.
Treat Cursor, Copilot and Gemini as instruction-only here. Native discovery
in those hosts is unverified.

## Install and inspect

In the application root, set SRC to the absolute path to the reviewed skill
folder. Choose the matching parent from the table. In this Bash example,
the parent is .agents/skills for project scope in Codex. Inspect the parent
path first. Reject symlinks or unexpected files in the source and destination.
Use a directory you control. Do not run concurrent updates.

```bash
set -eu
: "${SRC:?Set SRC to the reviewed skills/specter folder}"
parent=.agents/skills
dest="$parent/specter"
test -f "$SRC/SKILL.md"
mkdir -p "$parent"
if [ -e "$dest" ] || [ -L "$dest" ]; then
  diff -ru "$SRC" "$dest"
  echo "Already current"
else
  stage=$(mktemp -d "$parent/.stage.XXXXXXXX")
  cp -R "$SRC/." "$stage/"
  diff -ru "$SRC" "$stage"
  mv "$stage" "$dest"
fi
```

An identical copy needs no change. A difference stops the script for review.
Open a fresh session at the application root. Check for specter in the skill
list and ask with `$specter` in Codex or `/specter` in Claude Code. If missing,
check the selected scope, permissions and host version before retrying.

## Update, recover or remove

1. Compare the installed directory with the old source. Save a copy of any
   local edits outside skill search paths. Review differences against the new
   source and its metadata version before updating.
2. Stage the new directory on the same filesystem. Compare every file with
   the new source. Move the old directory to a unique backup path outside
   skill search paths. Rename the staged copy to the chosen destination.
3. On interruption, inspect both paths. Restore the backup if the destination
   is absent. If it exists, preserve it separately before restoring. Never
   overwrite a concurrent edit. Move abandoned staging folders out of scope.
4. Check discovery again in a fresh session. To remove the skill, move only
   that directory out of scope and confirm its absence. Keep team files,
   generated instructions, sibling skills and local backups intact.

## Check compatibility

Run these commands from the Specter source module. The Go test builds the CLI
from that checkout. CI runs it through `go test ./...`. It checks the package,
compares the verification table with CLI JSON and exits, and rejects an invalid
flag and a false pass. It also runs a Go test through failure and recovery and
uses synthetic JUnit reports for TypeScript and Python. These fixtures do not
test the quality of a model's answer.

```sh
go test -count=1 ./scripts -run '^TestSkill$'
```

For a pinned trusted binary, run
`python3 -I -B scripts/skill_contract.py /absolute/path/to/specter`.
