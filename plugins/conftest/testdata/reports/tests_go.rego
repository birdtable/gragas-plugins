package gragas.tests_go

# The report is taken by its whole path, which no file git tracks has.
mine contains item if {
	some item in input
	regex.match(`^([A-Za-z]:)?/`, item.path)
	endswith(item.path, "/report-go.json")
}

paths := {item.path | some item in mine}

at := min({item.path | some item in input})

events := [item.contents | some item in mine]

deny contains {"msg": "the Go test report is not there exactly once", "file": at} if count(paths) != 1

deny contains {"msg": sprintf("failed: %s %s", [e.Package, object.get(e, "Test", "")]), "file": path} if {
	some path in paths
	some e in events
	e.Action == "fail"
}

deny contains {"msg": sprintf("skipped: %s %s", [e.Package, e.Test]), "file": path} if {
	some path in paths
	some e in events
	e.Action == "skip"
	e.Test
}

ran if {
	some e in events
	e.Action == "pass"
	e.Test
}

deny contains {"msg": "the Go test report says no test ran", "file": path} if {
	some path in paths
	not ran
}

started contains [e.Package, object.get(e, "Test", "")] if {
	some e in events
	e.Action in {"start", "run"}
}

ended contains [e.Package, object.get(e, "Test", "")] if {
	some e in events
	e.Action in {"pass", "fail", "skip"}
}

deny contains {"msg": sprintf("started and never ended, so the report is cut off: %s %s", key), "file": path} if {
	some path in paths
	some key in started - ended
}
