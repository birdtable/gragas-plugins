package gragas.licences

# The spdx entry of checkers/licence-exceptions over pnpm's licence list, pnpm-lock.yaml and each package.json.

allowed := {"MIT", "MIT-0", "Apache-2.0", "BSD-2-Clause", "BSD-3-Clause", "ISC", "0BSD", "BlueOak-1.0.0", "MPL-2.0", "CC0-1.0", "Unlicense", "PSF-2.0", "Python-2.0", "CC-BY-3.0"}

operand(id) if regex.match(`^[A-Za-z0-9.+-]+( WITH [A-Za-z0-9.-]+)?$`, id)

inner(e) := regex.replace(e, `^\((.*)\)$`, "$1")

either(e) if {
	contains(inner(e), " OR ")
	not contains(inner(e), " AND ")
}

ids(e) := split(inner(e), " OR ") if either(e)

ids(e) := split(inner(e), " AND ") if not either(e)

satisfies(e) if {
	either(e)
	every id in ids(e) {
		operand(id)
	}
	some id in ids(e)
	id in allowed
}

satisfies(e) if {
	not either(e)
	every id in ids(e) {
		operand(id)
		id in allowed
	}
}

readable(l) if {
	every id in regex.split(` (?:OR|AND) `, replace(replace(l, "(", ""), ")", "")) {
		operand(id)
		not regex.match(`(?i)^(unknown|unlicensed)$`, id)
	}
}

say(path, text) := {"msg": sprintf("%s: %s (supply.licences.2)", [path, text]), "file": path}

locks contains i if {
	some i, d in input
	regex.match(`(^|/)pnpm-lock\.yaml$`, d.path)
}

lists contains i if {
	some i, d in input
	endswith(d.path, "/pnpm-licences.json")
}

# A list that is [] is not in the input, so the list's absence is said at the lock.
deny contains say(input[i].path, "there is no licence list") if {
	some i in locks
	count(lists) == 0
}

deny contains say(input[i].path, "this is not a licence list") if {
	some i in lists
	not a_list(input[i].contents)
}

a_list(c) if {
	is_object(c)
	not "error" in object.keys(c)
	every _, packages in c {
		is_array(packages)
		every p in packages {
			is_string(p.name)
			p.name != ""
		}
	}
}

held contains p.name if {
	some i in lists
	some packages in input[i].contents
	some p in packages
}

deny contains say(input[i].path, "the full list holds no package: was anything installed?") if {
	some i in lists
	a_list(input[i].contents)
	count(held) == 0
}

deny contains say(input[i].path, sprintf("%s: %s is not on the allowlist", [p.name, licence])) if {
	some i in lists
	some licence, packages in input[i].contents
	some p in packages
	not satisfies(licence)
	not readable(licence)
}

name_of(key) := regex.replace(regex.replace(key, `\(.*$`, ""), `(.)@[^@]*$`, "$1")

snapshots contains [name_of(key), object.get(value, "optional", false)] if {
	some i in locks
	some key, value in input[i].contents.snapshots
}

needed(name) if {
	some [n, optional] in snapshots
	n == name
	optional != true
}

optional_only(name) if {
	some [n, _] in snapshots
	n == name
	not needed(name)
}

importers(i) := {at | some d in input; d.path == input[i].path; some at, _ in d.contents.importers}

deny contains say(input[i].path, "the lock file is not a pnpm lock of version 9") if {
	some i in locks
	not version9(input[i].path)
}

version9(path) if {
	some d in input
	d.path == path
	regex.match(`^9\.`, sprintf("%v", [d.contents.lockfileVersion]))
}

deny contains say(input[i].path, "the lock file names no folder under importers") if {
	some i in locks
	count(importers(i)) == 0
}

manifest(i, at) := concat("", [trim_suffix(input[i].path, "pnpm-lock.yaml"), folder(at), "package.json"])

folder(".") := ""

folder(at) := concat("", [at, "/"]) if at != "."

there(path) if {
	some d in input
	d.path == path
}

deny contains say(input[i].path, sprintf("it names the folder %s, which has no package.json", [at])) if {
	some i in locks
	some at in importers(i)
	not there(manifest(i, at))
}

ours(spec) if regex.match(`^(workspace|link):`, spec)

real(name, spec) := name_of(trim_prefix(spec, "npm:")) if startswith(spec, "npm:")

real(name, spec) := name if not startswith(spec, "npm:")

deny contains say(input[m].path, sprintf("%s: package.json declares it, and the list does not hold it: is it installed?", [name])) if {
	some i in locks
	count(lists) > 0
	some at in importers(i)
	some m, d in input
	d.path == manifest(i, at)
	some field in ["dependencies", "devDependencies", "optionalDependencies"]
	some name, spec in d.contents[field]
	not ours(spec)
	not held[real(name, spec)]
	not optional_only(real(name, spec))
}
