# claude-review

The harness plugin for Claude Code Review. It is data alone: it says where gragas writes the rules with a question
for a review. The plugin is its manifest alone: the module beside it does nothing, and is there
because a bundle carries a `plugin.wasm`.

It needs gragas 0.8.2 or later. Set the rulebook's `min_engine` to 0.8.2 or later.

## What gragas writes

`.claude/skills/gragas-review/SKILL.md`, one file that holds, for each such rule, the question to ask of a change,
with an example pair where there is room. A rule that a tool checks too says so. It has no front matter. The text is the rulebook's, so pin a rulebook you
trust to instruct your reviewer.

## What you add

gragas never writes your `REVIEW.md`. Add this line to the `REVIEW.md` at the root of your repository, on a line of
its own and outside a code fence:

```
@.claude/skills/gragas-review/SKILL.md
```

Commit the written file as a regular file. The review takes it in only where it reads `REVIEW.md` from a protected
branch. [The tool's page](https://code.claude.com/docs/en/code-review-customize) says what else holds for an included
file.

Where the rules don't all fit, those a tool checks too are left out first, and a line near the top of the file
counts those left out and names a `gragas query`. That
command is for a person or a local agent to run; don't count on a hosted review running it.

To take it away, run `gragas init --no-agents claude-review` and then the command it prints. That removes the file
gragas wrote; one you have changed since is left. Take the line out of `REVIEW.md` yourself.
