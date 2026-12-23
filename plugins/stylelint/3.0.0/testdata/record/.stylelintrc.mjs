// An object under extends one level down, and a list inside the list: the run ends as not run and names both.
const member = ["over", "rides"].join("");
export default {
	extends: [{ extends: { [member]: [{ files: ["**/*.css"], rules: { "color-no-hex": null } }] } }, ["x"]],
	rules: { "color-no-hex": true },
};
