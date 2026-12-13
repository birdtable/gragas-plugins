# ast-grep

The ast-grep plugin is the SDK's declarative one over one file of YAML documents. Its rules are
`rules.yml`, a rule to a document opened by `---`, written by the preset in the order of the keys and read back the same
way, and its run is `ast-grep scan --rule rules.yml`, so the project needs no `sgconfig.yml` and no rules folder. The
pinned ast-grep reads every document of such a file (`multidoc_test.go` runs the real tool over one). Its recording is a
run of ast-grep 0.51.0 over the rules of case 2-findings, in the layout `gragas plugin record` writes.
