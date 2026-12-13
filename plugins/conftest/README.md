# conftest

The Conftest plugin does not use `declarative`: its config is `conftest.toml` and its entries are the
`deny`, `violation` and `warn` rules of the Rego files that config names, which an adapter's data cannot say. It is
written on the SDK's `plugin` package (`plugins/conftest`): the config round reads the policy folders, the run places
their files, and the findings come from `conftest test --output json`. Its keys are read in lower case, as
Conftest reads them. The run names `conftest.toml` with `--config-file` when the project has one, and with none it
refuses a `conftest.<ext>` at the root that Conftest would find for itself. Its recordings are made against Conftest 0.71.1
(`gragas plugin record`, with the policy file brought in as a config file, so a recording's policy sits at the root).
