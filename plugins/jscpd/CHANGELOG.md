# Changelog of the jscpd plugin

## 4.0.0

The first version. `plan`, `entries` and `findings` run jscpd 5.4 over the files at once, `build` writes `jscpd.json`,
and `compare` holds the project's own config to the same two numbers.
- A rule on trial is named as not done: jscpd has no warning level, so it fails a run.
