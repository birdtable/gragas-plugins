# danger

The plugin for Danger 14.2.2, run with `danger local`: the rules judge what a branch changes against its base.
It needs `git` twice. The proof of an example makes its repository with a `git` you name yourself, in the tools file or
the settings' `tool-paths`, as `git@<version>` (2.29 or later, below 3): without that line the run is not ready.
Danger itself takes `git` from the `PATH`.

## An example

One file, named as the manifest it stands for (`package.json`, `go.mod`), holds the manifest before the change, a
line `---`, and the manifest after it. A file of another name is refused. The plugin has `git` make a repository of two commits from it (`init`, `fast-import`, `rev-parse`), holds `git` to the
two names it computes itself, and then runs Danger on that. A `git` step that fails is a run that did not happen.

A run with no report, a report cut short, a line that is no rule's finding, or an example with no change is a run that
did not happen, never a clean one.

## Limits

- With the setting `netblock`, or at the level `sandboxed`, a proof works only where `git` stands in a folder the Danger
  step is given and `git` can read every config file of the machine it finds. Elsewhere, as with a `git` in `/usr/bin`
  or an `/etc/gitconfig`, the proof did not run. It is never a clean run.
- The machine's `git` config and attributes are not shut out. Where they hide the example's change, Danger reports no
  change or its rule file throws, and the run did not happen.
- Danger compares commits: what is not committed is not judged, so a hook before a commit sees nothing of it.
- A project's run is its own gate step, and the step sees only the exit code.
- The rule file does not read `rules.json`: a project's run judges the rule at error whatever the built file says.
  `build` names a rule that is off, at warning or on trial under `not_done`.
- With an external diff program set (`diff.external`, `GIT_EXTERNAL_DIFF`, a `diff.<name>.command`) or a text
  converter (`diff.<name>.textconv`), Danger may not read the change, so the script ends the run. It ends it for a
  converter that hides nothing too.
- gragas reads a project's rules from the first line of `run.sh`, and only where the rest is as `build` wrote it.
- The run line starts `run.sh`, which `build` writes beside `rules.json` with the rule file, here the test copy of
  `supply.bumps.1`. With no rule on, neither is written, and the line ends red. Windows needs Git's `sh`. The copy is
  for a first trial; after it, `build` is to take the rule from a package the entry names.
- The base is the merge base with `refs/remotes/origin/main`. On `main` itself that is the head, so nothing is judged
  and the run is green; a checkout of one commit alone has no base and ends red.
- A `.gitattributes` in a project can hide a change's lines. The rule reads whole files.
- In a partial clone `git` may fetch a missing object over the network.
- A file over 1 MiB reads as empty in this release of Danger; the rule then ends the run.
- A renamed manifest reads as empty before the change, and ends the run too.

## supply.bumps.1

The test copy of the rule does not see: the cooldown and the trial counts; a version written in a catalog or workspace
file; which change of a range is one commit; a project's own list of manifests, lock files or package families (it
takes every `package.json` and `go.mod`, and counts each package on its own); a dependency added or removed beside a
bump. Any line of `go.mod` that gives a module a version counts, an `exclude` too.
