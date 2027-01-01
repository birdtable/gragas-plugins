package gragas.modules_dependency_cruiser

mine contains item if {
	some item in input
	regex.match(`^([A-Za-z]:)?/`, item.path)
	endswith(item.path, "/report-dependency-cruiser.json")
}

paths := {item.path | some item in mine}

at := min({item.path | some item in input})

deny contains {"msg": "the dependency-cruiser report is not there exactly once", "file": at} if count(paths) != 1

ok(report) if {
	is_number(report.summary.totalCruised)
	report.summary.totalCruised > 0
}

deny contains {"msg": "the dependency-cruiser report says no module was cruised", "file": item.path} if {
	some item in mine
	not ok(item.contents)
}
