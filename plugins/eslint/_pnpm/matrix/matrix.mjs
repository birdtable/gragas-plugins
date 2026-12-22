import path from "node:path";
import { ESLint } from "eslint";

// One rule of the preset on at a time over every file, so a rule that dies hides no other; then the whole preset over
// the clean files. Prints one JSON object.
const dir = import.meta.dirname;
const { default: config } = await import(path.join(dir, "gragas.eslint.config.js"));
const rules = [...new Set(config.flatMap((o) => Object.keys(o.rules ?? {})))];
const files = ["js.js", "mjs.mjs", "cjs.cjs", "jsx.jsx", "ts.ts", "tsx.tsx"];
const clean = ["clean.js", "clean.mjs", "clean.cjs", "clean.jsx", "clean.ts"];
const run = (overrideConfig, names) => new ESLint({ cwd: dir, overrideConfigFile: true, overrideConfig }).lintFiles(names);
const dies = [];
for (const rule of rules) {
  const one = config.map((o) => (o.rules ? { ...o, rules: rule in o.rules ? { [rule]: o.rules[rule] } : {} } : o));
  for (const file of files) {
    try {
      const [result] = await run(one, [file]);
      const fatal = result.messages.find((m) => m.fatal);
      if (fatal) dies.push(`${rule} on ${file}: ${fatal.message}`);
    } catch (e) {
      dies.push(`${rule} on ${file}: ${String(e.message).split("\n")[0]}`);
    }
  }
}
const findings = {};
for (const file of clean) {
  try {
    const [result] = await run(config, [file]);
    findings[file] = result.messages.map((m) => (m.fatal ? "fatal: " + m.message : m.ruleId));
  } catch (e) {
    findings[file] = ["fatal: " + String(e.message).split("\n")[0]];
  }
}
console.log(JSON.stringify({ rules: rules.length, dies, findings }));
