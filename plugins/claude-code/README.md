# claude-code

The harness plugin for Claude Code. It is data alone: it says where gragas writes a project's rules for this tool,
and which hook gives the tool the rules for the file it edits. The plugin is its manifest alone: the module beside
it does nothing, and is there because a bundle carries a `plugin.wasm`.

It needs a gragas that reads plugin contract 4. Set the rulebook's `min_engine` to that version or later.

## What gragas writes

- `.claude/rules/gragas/index.md`, which the tool loads when it starts
  ([rules folder](https://code.claude.com/docs/en/memory#set-up-rules)).
- One rule file beside it for each set of file patterns, with the patterns as a `paths` list. The tool loads such a
  file when it reads or edits a file that matches
  ([path-specific rules](https://code.claude.com/docs/en/memory#path-specific-rules)). It usually
  [reads a file before it edits it](https://code.claude.com/docs/en/tools-reference#edit-tool-behavior), so the
  rules are there before the edit. That is not certain: some models can edit a file they haven't read, and a change
  made by a shell command doesn't load them.

The folder is gragas's own, apart from the project's other rule files.

The index is loaded at every start and the agent reads the rules as instructions, for everybody in the project.
The text is the rulebook's, so pin a rulebook you trust to instruct your agent.

A rule file with `paths` that is over the tool's size limit, 40,000 characters with a 200K context window and more
with a larger one, reaches the agent only in its first part
([size limit](https://code.claude.com/docs/en/memory#claude-ignores-the-end-of-my-subdirectory-claude-md)).

## The hook

gragas prints the hook and never writes it. Add it to
[`.claude/settings.json`](https://code.claude.com/docs/en/settings) yourself, for the event
[`PreToolUse`](https://code.claude.com/docs/en/hooks#pretooluse), matching `Edit|Write`, running:

```
gragas query rules-for-files --hook --file-at tool_input.file_path --answer-at hookSpecificOutput.additionalContext --answer-with hookSpecificOutput.hookEventName=PreToolUse --size-guard 1200
```

The hook adds context only. It never allows or refuses an edit. Everybody who uses the project needs gragas 0.5.0 or
later: an older gragas doesn't know these flags and ends with an error that Claude Code takes as a
[refusal of the edit](https://code.claude.com/docs/en/hooks#exit-code-2).

The tool shows this text
[beside the edit's result](https://code.claude.com/docs/en/hooks#add-context-for-claude), so the agent reads it
after that edit, not before it. The rule files are what it can have earlier.

The tool takes [at most 10,000 characters](https://code.claude.com/docs/en/hooks#json-output) from a hook. An answer
can still go over that when one rule is very long or there are very many groups of rules or notes, and the tool then
shows a preview and the path of a file that holds the whole text.

`NotebookEdit` is not matched.

To take it away, run `gragas init --no-agents claude-code` and then the command it prints. That removes the files
gragas wrote; one you have changed since is left. Take the hook out of `.claude/settings.json` yourself: gragas never
wrote it, so it stays and goes on answering.
