// An object under extends with overrides of its own, one level down, and a list inside the list: the run ends as not
// run and names both.
export default {
	extends: [{ extends: { overrides: [{ files: ["**/*.css"], rules: { "color-no-hex": null } }] } }, ["x"]],
	rules: { "color-no-hex": true },
};
