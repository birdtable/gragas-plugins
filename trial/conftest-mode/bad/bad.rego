package gragas.bad

import rego.v1

# A file with a line BAD is named.
deny contains {"msg": f.path} if {
	some f in input
	some e in f.contents
	e.Original == "BAD"
}
