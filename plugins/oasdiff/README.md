# oasdiff

The oasdiff plugin reports the breaking changes between two OpenAPI descriptions, for the `api-spec` target. It takes
oasdiff 1.45.0 alone: the rules its entries list (`rules.go`) are that release's, as `oasdiff checks changelog` lists
them.

oasdiff compares two documents and a run takes one example file, so the file holds both: the base, a `---` line, then
the revision. This form is for example pairs only. A project's own gate run gives oasdiff its base from git and isn't
this plugin's work.

The `---` is at column 0, alone or followed by a comment; one on the first line opens the base and splits nothing. A
file that does not hold two documents is refused. A side with no `openapi` key, or no path with an operation, was not compared, so the run
did not run. A `$ref` to another file or a URL is never followed (`--allow-external-refs=false`), so such a document
makes a run that did not run.

A finding is keyed by oasdiff's rule id and names the example file. Where oasdiff places the change in the revision,
its line is the line of the example file; a change it places only in the base, such as a removal, has no line. oasdiff
itself passes over some breaking changes in an operation marked `x-stability-level: draft` or `alpha`.

The config is a severity levels file (`.txt`): a rule id and `err`, `warn`, `info` or `none` on each line. An
`.oasdiff` or `oasdiff` config file is served only when it sets nothing: each of its keys can hide findings or decide
what fails, or names a file that does, so it is refused by name. The run always names its own empty config, so oasdiff
looks none up. oasdiff runs no config file as code, so `code_configs` is empty.

The config round also asks oasdiff for its list of rules, and the entries are refused when its ids or levels differ
from `rules.go`, because the preset switches off only what is named there.

The preset writes the severity levels file, and gives `none` to every error and warning rule that nothing binds, so no
other rule runs. It holds no mark, because oasdiff reads no comment in it.

`testdata/record.json` plans the recordings of oasdiff 1.45.0; none is recorded yet.
