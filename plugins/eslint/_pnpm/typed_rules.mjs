// Prints typed_rules.json from the installed typescript-eslint: each rule, and whether it needs type information, by the
// package's own metadata (meta.docs.requiresTypeChecking).
import tseslint from "typescript-eslint";

const { rules, meta } = tseslint.plugin;
const names = Object.keys(rules).sort();
const typed = Object.fromEntries(names.map((n) => [n, rules[n].meta.docs?.requiresTypeChecking === true]));
process.stdout.write(JSON.stringify({ package: "typescript-eslint", version: meta.version, rules: typed }, null, 2) + "\n");
