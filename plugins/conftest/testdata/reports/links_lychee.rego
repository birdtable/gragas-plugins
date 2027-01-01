package gragas.links_lychee

mine contains item if {
	some item in input
	regex.match(`^([A-Za-z]:)?/`, item.path)
	endswith(item.path, "/report-lychee.json")
}

paths := {item.path | some item in mine}

at := min({item.path | some item in input})

deny contains {"msg": "the lychee report is not there exactly once", "file": at} if count(paths) != 1

ok(report) if {
	report.total > 0
	report.successful > 0
	report.errors == 0
	report.timeouts == 0
	report.unknown == 0
	report.unsupported == 0
}

deny contains {"msg": "the lychee report says a link failed, or no link was looked at", "file": item.path} if {
	some item in mine
	not ok(item.contents)
}
