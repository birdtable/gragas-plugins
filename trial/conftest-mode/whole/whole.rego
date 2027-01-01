package gragas.whole

import rego.v1

text(f) := concat("\n", [e.Original | some e in f.contents])

# One line a file: its path and the digest of the text put together again.
deny contains {"msg": sprintf("%s %s", [crypto.sha256(text(f)), f.path])} if some f in input

# A YAML or JSON file read out of its lines.
warn contains {"msg": sprintf("yaml %s %v", [f.path, yaml.unmarshal(text(f))])} if {
	some f in input
	endswith(f.path, ".yml")
	yaml.is_valid(text(f))
}
