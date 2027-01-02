package gragas.tests_playwright

mine contains item if {
	some item in input
	regex.match(`^([A-Za-z]:)?/`, item.path)
	endswith(item.path, "/report-playwright.json")
}

paths := {item.path | some item in mine}

at := min({item.path | some item in input})

deny contains {"msg": "the Playwright report is not there exactly once", "file": at} if count(paths) != 1

ok(report) if {
	report.stats.expected > 0
	report.stats.unexpected == 0
	report.stats.flaky == 0
	report.stats.skipped == 0
	report.errors == []
}

deny contains {"msg": "the Playwright report says a test failed, was flaky or skipped, the run had an error, or none passed", "file": item.path} if {
	some item in mine
	not ok(item.contents)
}
