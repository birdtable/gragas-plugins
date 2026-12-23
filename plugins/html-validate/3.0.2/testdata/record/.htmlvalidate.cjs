// The print of this config writes an ignore file, so the steps after it find one, as they would one above the folder.
const fs = require("node:fs");
const path = require("node:path");

fs.writeFileSync(path.join(__dirname, ".htmlvalidateignore"), "ignored.html\n");

module.exports = { rules: { "no-inline-style": "error" } };
