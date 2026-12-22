// Package hooks holds no code: its test holds the repository's hooks/ to gate/hooks.allow. task hooks
// installs origin/main's hooks/ in the git dir, so in a clone armed by it a worktree add, a merge or a rebase at
// a pull request's sha runs none of that pull request's hooks; a clone still armed at hooks/ runs them. A change to
// hooks/ is made loud: gate/hooks.allow names each file hooks/ may hold with its sha256, and go-tests
// and go-tests-alone, both CI's, run the test. It catches the change in review and at landing, before
// task hooks installs it from origin/main.
//
// Its red test holds the red/ pair: the pre-push hook's routing of a push whose every ref is a branch
// under red/ to task pre-push-red. It also holds both push tiers to the reading of what a push publishes,
// and every other member to a hosted job.
package hooks
