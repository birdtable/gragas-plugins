package gragas.files_agnix

mine contains item if {
	some item in input
	regex.match(`^([A-Za-z]:)?/`, item.path)
	endswith(item.path, "/report-agnix.json")
}

paths := {item.path | some item in mine}

at := min({item.path | some item in input})

deny contains {"msg": "the agnix report is not there exactly once", "file": at} if count(paths) != 1

ok(report) if {
	is_number(report.files_checked)
	report.files_checked > 0
}

deny contains {"msg": "the agnix report says no file was checked", "file": item.path} if {
	some item in mine
	not ok(item.contents)
}
