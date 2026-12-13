package main

import rego.v1

deny_no_latest contains msg if {
	input.image == "latest"
	msg := "image must not be latest"
}

warn_no_owner contains msg if {
	not input.owner
	msg := "owner should be set"
}

violation contains {"msg": "plain violation"} if {
	input.bad
}
