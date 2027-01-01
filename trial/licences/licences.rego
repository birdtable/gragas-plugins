package gragas.licences

import rego.v1

allowed := {"MIT"}

lists := [f |
	some f in input
	regex.match(`^([A-Za-z]:)?/`, f.path)
	endswith(f.path, "/pnpm-licences.json")
]

manifests := [f |
	some f in input
	endswith(f.path, "/package.json")
	startswith(f.path, "./")
]

listed := {p.name |
	some l
	some p in lists[0].contents[l]
}

named := {f.path |
	some f in input
	endswith(f.path, "pnpm-licences.json")
}

deny contains {"msg": sprintf("not one licence list: %d of %v", [count(lists), named]), "file": "package.json"} if count(lists) != 1

deny contains {"msg": "the licence list is empty", "file": "package.json"} if count(lists[0].contents) == 0

deny contains {"msg": sprintf("licence %s: %s", [l, p.name]), "file": "package.json"} if {
	some l
	some p in lists[0].contents[l]
	not l in allowed
}

deny contains {"msg": sprintf("%s declares %s, which the list does not hold", [m.path, name]), "file": m.path} if {
	some m in manifests
	some group in ["dependencies", "devDependencies"]
	some name, v in m.contents[group]
	not regex.match(`^(workspace|link|file):`, v)
	not name in listed
}
