package gragas.ports

# The consumer's list of the fields it reads, <name>.reads.json, is held against the provider's JSON Schema, whose
# $ref are followed by reachability over (place in the schema, segments read).

lists contains i if {
	some i, d in input
	endswith(d.path, ".reads.json")
}

schemas(i) := [d.contents |
	some d in input
	endswith(d.path, concat("", ["/", input[i].contents.schema]))
]

say(i, text) := {"msg": sprintf("%s: %s (arch.ports.7)", [input[i].path, text]), "file": input[i].path}

deny contains say(i, "the list names no field") if {
	some i in lists
	count(object.get(input[i].contents, "fields", [])) == 0
}

deny contains say(i, "its schema is not one file of the run") if {
	some i in lists
	count(schemas(i)) != 1
}

places(doc) := {p: v | walk(doc, [p, v]); is_object(v)}

target(ref) := [replace(replace(part, "~1", "/"), "~0", "~") | some n, part in split(ref, "/"); n > 0] if startswith(ref, "#")

id(p, k) := json.marshal([p, k])

# The places and segment counts one step from a place with k segments read.
next(doc, all, segs, p, k, strict) := {id(q, k) | q := target(all[p]["$ref"]); all[q]} |
	{id(array.concat(p, [word, n]), k) | some word in ["allOf", "anyOf", "oneOf"]; some n, _ in all[p][word]} |
	{id(array.concat(p, ["items"]), k + 1) | segs[k] == "[]"; all[p].items} |
	{id(array.concat(p, ["properties", segs[k]]), k + 1) |
		all[p].properties[segs[k]]
		present(all[p], segs[k], strict)
	}

present(_, _, false)

present(node, name, true) if name in node.required

segments(field) := split(replace(field, "[]", ".[]"), ".")

found(doc, field, strict) if {
	all := places(doc)
	segs := segments(field)
	graph_of := {id(p, k): next(doc, all, segs, p, k, strict) |
		some p, _ in all
		some k in numbers.range(0, count(segs))
	}
	some p, _ in all
	id(p, count(segs)) in graph.reachable(graph_of, {id([], 0)})
}

deny contains say(i, sprintf("the provider has no field %s", [field])) if {
	some i in lists
	count(schemas(i)) == 1
	some field in input[i].contents.fields
	not found(schemas(i)[0], field, false)
}

deny contains say(i, sprintf("the field %s is optional at the provider, and no exception names it", [field])) if {
	some i in lists
	count(schemas(i)) == 1
	some field in input[i].contents.fields
	found(schemas(i)[0], field, false)
	not found(schemas(i)[0], field, true)
	not field in object.get(input[i].contents, "optional", [])
}
