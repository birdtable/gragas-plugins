package gragas.tests_node

mine contains item if {
	some item in input
	regex.match(`^([A-Za-z]:)?/`, item.path)
	endswith(item.path, "/report-node.xml")
}

paths := {item.path | some item in mine}

at := min({item.path | some item in input})

deny contains {"msg": "the Node test report is not there exactly once", "file": at} if count(paths) != 1

# One element stands as it is, more of one name as an array.
is_case(p, v) if {
	p[count(p) - 1] == "testcase"
	not is_array(v)
}

is_case(p, _) if {
	p[count(p) - 2] == "testcase"
	is_number(p[count(p) - 1])
}

cases contains [item.path, p, v] if {
	some item in mine
	walk(item.contents, [p, v])
	is_case(p, v)
}

deny contains {"msg": "the Node test report holds no test", "file": path} if {
	some path in paths
	count(cases) == 0
}

deny contains {"msg": sprintf("the Node test report holds a %s", [word]), "file": item.path} if {
	some item in mine
	walk(item.contents, [p, _])
	some word in {"failure", "error", "skipped"}
	p[count(p) - 1] == word
}

# A file that ran no test is a test case of its own name.
its_own(name, file) if file == name

its_own(name, file) if endswith(file, sprintf("/%s", [name]))

its_own(name, file) if endswith(file, sprintf("\\%s", [name]))

deny contains {"msg": sprintf("the file %s reported no test", [c["-name"]]), "file": path} if {
	some [path, _, c] in cases
	its_own(c["-name"], c["-file"])
}

# Without the file of each test the line above says nothing.
deny contains {"msg": "the Node test report does not name each test's file", "file": path} if {
	some [path, _, c] in cases
	object.get(c, "-file", "") == ""
}
