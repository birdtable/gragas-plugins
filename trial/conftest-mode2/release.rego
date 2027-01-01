package gragas.release

# A job that makes a release tag has before it a step that compares the API: its own, or one of a job it needs.

flows contains i if {
	some i, d in input
	regex.match(`(^|/)\.github/workflows/[^/]+\.ya?ml$`, d.path)
}

jobs(i) := object.get(input[i].contents, "jobs", {})

steps(i, j) := object.get(jobs(i)[j], "steps", [])

tagging(s) if regex.match(`git\s+push[^\n]*(--tags|--follow-tags|refs/tags/|\$\{?(TAG|VERSION)\b)|gh\s+release\s+create`, s.run)

tagging(s) if regex.match(`^(softprops/action-gh-release|ncipollo/release-action)@`, s.uses)

comparing(s) if {
	regex.match(`(^|\s|/)(gorelease|apidiff|api-extractor)(\s|@|$)`, s.run)
	not s["continue-on-error"]
	not s["if"]
}

as_set(v) := {v} if is_string(v)

as_set(v) := {x | some x in v} if is_array(v)

needs(i) := {j: as_set(object.get(job, "needs", [])) | some j, job in jobs(i)}

# A condition that runs a job whatever its needs gave lets the tag through.
forced(i, j) if regex.match(`always\(\)|cancelled\(\)|failure\(\)`, jobs(i)[j]["if"])

checked(i, j, n) if {
	some k, s in steps(i, j)
	k < n
	comparing(s)
}

checked(i, j, _) if {
	not forced(i, j)
	some before in graph.reachable(needs(i), {j})
	before != j
	not jobs(i)[before]["continue-on-error"]
	some s in steps(i, before)
	comparing(s)
}

deny contains {"msg": sprintf("%s: job %s tags a release with no API compare before it (supply.release.2)", [input[i].path, j]), "file": input[i].path} if {
	some i in flows
	some j, _ in jobs(i)
	some n, s in steps(i, j)
	tagging(s)
	not checked(i, j, n)
}
