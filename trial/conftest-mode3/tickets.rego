package gragas.tickets

document(d) if regex.match(`^([A-Za-z]:)?/.*/gragas-text\.json$`, d.path)

texts contains [d.contents.path, d.contents.contents] if {
	some d in input
	document(d)
}

register(path) if endswith(path, "/register.md")

rows contains [path, n, id, status, issue] if {
	some [path, text] in texts
	register(path)
	some n, line in split(text, "\n")
	cells := [trim_space(c) | some c in split(line, "|")]
	id := trim(cells[1], "`*")
	regex.match(`^[A-Z]+-\d+$`, id)
	status := lower(concat("", array.slice(cells, 2, 3)))
	issue := concat("", array.slice(cells, 3, 4))
}

ids := {id | some [_, _, id, _, _] in rows}

kinds := concat("|", sort({split(id, "-")[0] | some id in ids}))

cited contains [path, id] if {
	count(ids) > 0
	around := sprintf(`[\w.-]*(?:%s)-\d+[\w-]*`, [kinds])
	exact := sprintf(`^(?:%s)-\d+$`, [kinds])
	some [path, text] in texts
	not register(path)
	some id in regex.find_n(around, text, -1)
	regex.match(exact, id)
}

deny contains {"msg": sprintf("%s: %s has no row in the register (agents.tickets.8)", [path, id]), "file": path} if {
	some [path, id] in cited
	not id in ids
}

deny contains {"msg": sprintf("%s line %d: %s is open and has no issue link (agents.tickets.8)", [path, n + 1, id]), "file": path} if {
	some [path, n, id, "open", issue] in rows
	not regex.match(`https?://|#\d+`, issue)
}

deny contains {"msg": sprintf("%s: %s has a second row (agents.tickets.8)", [path, id]), "file": path} if {
	some id in ids
	at := [[p, n] | some [p, n, i, _, _] in rows; i == id]
	count(at) > 1
	path := at[0][0]
}

deny contains {"msg": sprintf("%s: holds no row (agents.tickets.8)", [path]), "file": path} if {
	some [path, _] in texts
	register(path)
	count(rows) == 0
}
