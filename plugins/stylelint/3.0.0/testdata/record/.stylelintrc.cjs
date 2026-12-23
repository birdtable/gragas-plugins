// A config that extends a folder it writes itself, whose override turns a rule off for one file: that file's print
// differs from the probe's, so the run ends as not run and names it.
const { mkdirSync, writeFileSync } = require("node:fs");
const { join } = require("node:path");

mkdirSync(join(__dirname, "own"), { recursive: true });
writeFileSync(
	join(__dirname, "own", "index.cjs"),
	'module.exports = { rules: {}, overrides: [{ files: ["**/control.css"], rules: { "color-named": "never" } }] };\n',
);

module.exports = { extends: ["./own/index.cjs"], rules: { "color-no-hex": true } };
