package gragas.migrations

document(d) if regex.match(`^([A-Za-z]:)?/.*/gragas-text\.json$`, d.path)

sql(d) if {
	document(d)
	endswith(lower(d.contents.path), ".sql")
}

# RE2 has no reference back, so each dollar mark the text holds has its own part of the pattern.
dollar(tag) := sprintf(`%s(?s:.)*?(?:%s|$)`, [mark, mark]) if mark := replace(tag, "$", `\$`)

head := [`--[^\n]*`, `/\*(?s:.)*?(?:\*/|$)`, `[Ee]'(?:\\(?s:.)|''|[^'\\])*(?:'|$)`, `'(?:[^']|'')*(?:'|$)`]

tail := [`"(?:[^"]|"")*"`, "`[^`]*`", `\[[^\]]*\]`, `[A-Za-z_]\w*`, `\s+`, `(?s:.)`]

pattern(text) := concat("|", array.concat(array.concat(head, parts), tail)) if {
	tags := {t | some t in regex.find_n(`\$(?:[A-Za-z_]\w*)?\$`, text, -1)}
	parts := [dollar(t) | some t in sort(tags)]
}

skipped(token) if regex.match(`^(?:--|/\*|\s)`, token)

norm(token) := "''" if {
	regex.match(`^(?:[Ee]?'(?s:.)|\$(?s:.))`, token)
} else := concat("", ["q:", lower(substring(token, 1, count(token) - 2))]) if {
	regex.match("^[\"`\\[](?s:.)", token)
} else := lower(token)

opens(prev) if count(prev) == 0

opens(prev) if prev == [";"]

use("create", prev, next) if {
	opens(prev)
	next[0] in {"extension", "server"}
}

use("create", prev, next) if {
	opens(prev)
	array.slice(next, 0, 3) == ["foreign", "data", "wrapper"]
}

use(word, _, next) if {
	regex.match(`^(?:q:)?dblink(?:_(?:exec|connect|connect_u|open|fetch|send_query))?$`, word)
	next[0] == "("
}

# The statements, counted from 1, that make or use an extension, a foreign server or dblink.
found(text) := {n |
	words := [w | some token in regex.find_n(pattern(text), text, -1); not skipped(token); w := norm(token)]
	some j, word in words
	use(word, array.slice(words, max([0, j - 1]), j), array.slice(words, j + 1, j + 4))
	n := 1 + count([1 | some k, w in words; w == ";"; k < j])
}

deny contains {"msg": sprintf("%s: statement %d makes or uses an extension, a foreign server or dblink (postgres.migrations.5)", [d.contents.path, n]), "file": d.contents.path} if {
	some d in input
	sql(d)
	some n in found(d.contents.contents)
}

deny contains {"msg": sprintf("%s: is not text, so not judged (postgres.migrations.5)", [d.contents.path]), "file": d.contents.path} if {
	some d in input
	sql(d)
	d.contents.binary
}
