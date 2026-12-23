// A config that extends a file it writes itself, one with a function in its inline elements, and a package that is not
// there: the run ends as not run and names both.
const { writeFileSync } = require("node:fs");
const { join } = require("node:path");

writeFileSync(join(__dirname, "shared.cjs"), 'module.exports = { elements: [{ "my-el": { flow: () => true } }] };\n');

module.exports = { extends: ["./shared.cjs", "no-such-config"] };
