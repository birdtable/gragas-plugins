package gragas.tests_vitest

mine contains item if {
	some item in input
	regex.match(`^([A-Za-z]:)?/`, item.path)
	endswith(item.path, "/report-vitest.json")
}

paths := {item.path | some item in mine}

at := min({item.path | some item in input})

deny contains {"msg": "the Vitest report is not there exactly once", "file": at} if count(paths) != 1

ok(report) if {
	report.success == true
	report.numPassedTests > 0
	report.numPendingTests == 0
	report.numTodoTests == 0
	report.numPendingTestSuites == 0
}

deny contains {"msg": "the Vitest report's sums say a test failed, was skipped, is to do, or none passed", "file": item.path} if {
	some item in mine
	not ok(item.contents)
}

statuses(report) := [object.get(a, "status", "none") |
	some f in report.testResults
	some a in f.assertionResults
]

deny contains {"msg": "the Vitest report names no test", "file": item.path} if {
	some item in mine
	count(statuses(item.contents)) == 0
}

deny contains {"msg": sprintf("a test's status is %s, not passed", [s]), "file": item.path} if {
	some item in mine
	some s in statuses(item.contents)
	s != "passed"
}
