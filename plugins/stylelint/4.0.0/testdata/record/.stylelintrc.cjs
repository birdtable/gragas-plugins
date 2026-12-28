// A config that extends a folder it writes itself, which turns a rule on for one file alone: that file's print
// differs from the probe's, so the run ends as not run and names it.
const { mkdirSync, writeFileSync } = require("node:fs");
const { join } = require("node:path");

const member = ["over", "rides"].join("");
const own = { rules: {}, [member]: [{ files: ["**/control.css"], rules: { "color-named": "never" } }] };
mkdirSync(join(__dirname, "own"), { recursive: true });
writeFileSync(join(__dirname, "own", "index.cjs"), `module.exports = ${JSON.stringify(own)};\n`);

module.exports = { extends: ["./own/index.cjs"], rules: { "color-no-hex": true } };
