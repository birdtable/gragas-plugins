package main

// The rules of squawk 2.75.0, from the Rule enum of crates/squawk_linter/src/lib.rs: the names a finding or a config
// carries. syntax-error is not in the enum: the reporter gives it to a file that does not parse, whatever the config.

// syntaxError is the key of a file squawk cannot parse.
const syntaxError = "syntax-error"

// unusedIgnore is in the enum, and squawk prints it, but TryFrom<&str> for Rule (crates/squawk_linter/src/lib.rs) has no
// arm for it, so a config that names it does not load: it is always on.
const unusedIgnore = "unused-ignore"

// alias is a name a config may give that no finding carries, and the rules it stands for (Rule::expands_to).
const alias = "require-timeout-settings"

var aliased = []string{"require-lock-timeout", "require-statement-timeout"}

// defaultRules run unless excluded.
var defaultRules = []string{
	"require-concurrent-index-creation",
	"require-concurrent-index-deletion",
	"constraint-missing-not-valid",
	"adding-field-with-default",
	"adding-foreign-key-constraint",
	"changing-column-type",
	"adding-not-nullable-field",
	"adding-serial-primary-key-field",
	"renaming-column",
	"renaming-table",
	"disallowed-unique-constraint",
	"ban-drop-database",
	"prefer-bigint-over-int",
	"prefer-bigint-over-smallint",
	"prefer-identity",
	"prefer-repack",
	"prefer-robust-stmts",
	"prefer-text-field",
	"prefer-timestamp-tz",
	"ban-char-field",
	"ban-drop-column",
	"ban-drop-table",
	"ban-drop-not-null",
	"transaction-nesting",
	"adding-required-field",
	"ban-concurrent-index-creation-in-transaction",
	"ban-create-domain-with-constraint",
	"ban-alter-domain-with-add-constraint",
	"ban-truncate-cascade",
	"ban-uncommitted-transaction",
	"require-enum-value-ordering",
	"identifier-too-long",
	"require-concurrent-partition-detach",
	"require-concurrent-reindex",
	"require-lock-timeout",
	"require-statement-timeout",
	"ban-duplicate-column-assignments",
	"ban-drop-view",
	"ban-drop-function",
	"ban-drop-type",
	"ban-drop-default",
	"ban-drop-schema",
	"ban-drop-sequence",
	"ban-drop-domain",
	"ban-drop-constraint",
	"ban-drop-generated-expression",
	"renaming-object",
	"ban-set-schema",
	"ban-alter-identity",
	"ban-drop-extension",
}

// optInRules run only when included_rules names them (Rule::is_opt_in).
var optInRules = []string{
	"require-table-schema",
	"ban-drop-trigger",
	"ban-alter-generated-expression",
	"ban-drop-index",
	"ban-set-default",
	"ban-disable-trigger",
	"ban-replica-identity",
	"ban-drop-policy",
	"ban-revoke",
	"ban-replace-view-function",
	"ban-alter-policy-condition",
	"ban-alter-policy-roles",
	"ban-create-policy",
	"ban-alter-function-options",
	"ban-alter-view-options",
	"ban-alter-role-options",
	"ban-alter-database-options",
	"ban-alter-row-level-security",
	"ban-new-write-restriction",
	"ban-add-enum-value",
	"ban-add-composite-attribute",
	"ban-add-column",
	"ban-detach-inheritance",
	"ban-alter-sequence-values",
	"ban-alter-system-options",
	"ban-alter-extension",
}
