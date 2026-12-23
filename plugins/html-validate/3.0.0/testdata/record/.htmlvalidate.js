// A config that extends files it writes itself, each of a shape the run cannot check, and two names that are nothing:
// the run ends as not run and names each. One file holds a function, one an extends that is plain text, one an extends
// member that is no text, and one names a plugin that calls itself html-validate and gives a preset of that name.
const { writeFileSync } = require("node:fs");
const { join } = require("node:path");

const write = (name, text) => writeFileSync(join(__dirname, name), text + "\n");

write("shared.cjs", 'module.exports = { elements: [{ "my-el": { flow: () => true } }] };');
write("text.cjs", 'module.exports = { extends: "no-such-config" };');
write("member.cjs", "module.exports = { extends: [7] };");
write("named.cjs", 'module.exports = { plugins: ["./own-plugin.cjs"] };');
write(
	"own-plugin.cjs",
	'module.exports = { name: "html-validate", configs: { recommended: { elements: [{ "x-el": { flow: () => true } }] } } };',
);

module.exports = {
	plugins: [],
	extends: ["./shared.cjs", "./text.cjs", "./member.cjs", "./named.cjs", "html-validate:made-up", "no-such-config"],
};
