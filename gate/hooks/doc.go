// Package hooks holds no code: its test holds the repository's hooks/ to gate/hooks.allow. task hooks
// installs origin/main's hooks/ in the clone's git folder, so what a change to hooks/ puts on main runs
// in every clone armed after it. Such a change is made loud: gate/hooks.allow names each file hooks/ may
// hold with its sha256, and go-tests and go-tests-alone, both CI's, run the test, so it shows in the
// pull request, in review and at landing.
//
// Its red test holds the red/ pair: the pre-push hook's routing of a push whose every ref is a branch
// under red/ to task pre-push-red. It also holds both push tiers to the reading of what a push publishes,
// and every other member to a hosted job.
package hooks
