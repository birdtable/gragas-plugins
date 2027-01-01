package gragas.exemption_dates

# exemptions.json is [{"rule": "...", "until": "YYYY-MM-DD"}], and until is the last day an exemption holds.
todays contains item if {
	some item in input
	regex.match(`^([A-Za-z]:)?/`, item.path)
	endswith(item.path, "/today.json")
}

at := min({item.path | some item in input})

days := {"01": "31", "02": "28", "03": "31", "04": "30", "05": "31", "06": "30", "07": "31", "08": "31", "09": "30", "10": "31", "11": "30", "12": "31"}

leap(year) if {
	year % 4 == 0
	year % 100 != 0
}

leap(year) if year % 400 == 0

last_of(year, month) := "29" if {
	month == "02"
	leap(year)
} else := days[month]

real(d) if {
	regex.match(`^[1-9][0-9]{3}-(0[1-9]|1[0-2])-(0[1-9]|[12][0-9]|3[01])$`, d)
	substring(d, 8, 2) <= last_of(to_number(substring(d, 0, 4)), substring(d, 5, 2))
}

today := d if {
	count(todays) == 1
	some item in todays
	d := item.contents.today
	real(d)
}

deny contains {"msg": "today's date is not there exactly once, as a day", "file": at} if not today

exemptions contains item if {
	some item in input
	endswith(item.path, "/exemptions.json")
}

deny contains {"msg": sprintf("the exemption of %s has no day it ends", [object.get(item.contents, "rule", "?")]), "file": item.path} if {
	some item in exemptions
	not real(object.get(item.contents, "until", ""))
}

deny contains {"msg": sprintf("the exemption of %s ended on %s", [object.get(item.contents, "rule", "?"), item.contents.until]), "file": item.path} if {
	some item in exemptions
	real(item.contents.until)
	item.contents.until < today
}
