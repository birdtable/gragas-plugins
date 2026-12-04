// Package hooks holds no code: its test holds the repository's hooks/ to gate/hooks.allow. task hooks
// points core.hooksPath at hooks/, so a worktree add, a merge or a rebase at a pull request's sha runs
// that pull request's own hooks. Until hooks stop running from the pull request's tree, a change to
// hooks/ is made loud: gate/hooks.allow names each file hooks/ may hold with its sha256, and go-tests
// and go-tests-alone, both in task ci, which CI's members job runs, run the test. It runs after a
// checkout, so it cannot stop a hook that runs on the checkout itself; it catches the change in CI,
// in review and at landing.
package hooks
