// Prints listed_rules.json from the installed plugins: each one's version, its rules, and those that need type
// information where the package says so: @vitest/eslint-plugin by meta.docs.requiresTypeChecking, @eslint-react by the
// rules its disable-type-checked config turns off. @tanstack/eslint-plugin-query says it of none.
import { readFileSync } from "node:fs";
import tanstack from "@tanstack/eslint-plugin-query";
import react from "@eslint-react/eslint-plugin";
import vitest from "@vitest/eslint-plugin";

const version = (name) => JSON.parse(readFileSync(`node_modules/${name}/package.json`, "utf8")).version;
const listed = (name, plugin, typed) => [
  name,
  { version: version(name), rules: Object.keys(plugin.rules).sort(), typed: typed.sort() },
];

const out = Object.fromEntries([
  listed(
    "@eslint-react/eslint-plugin",
    react,
    Object.keys(react.configs["disable-type-checked"].rules).map((key) => key.replace("@eslint-react/", "")),
  ),
  listed("@tanstack/eslint-plugin-query", tanstack, []),
  listed(
    "@vitest/eslint-plugin",
    vitest,
    Object.keys(vitest.rules).filter((n) => vitest.rules[n].meta.docs?.requiresTypeChecking === true),
  ),
]);
process.stdout.write(JSON.stringify(out, null, 2) + "\n");
