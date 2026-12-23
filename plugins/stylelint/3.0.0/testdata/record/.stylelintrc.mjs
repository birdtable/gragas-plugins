// An object under extends with overrides of its own, one level down: the run ends as not run and names it.
export default {
	extends: [{ extends: { overrides: [{ files: ["**/*.css"], rules: { "color-no-hex": null } }] } }],
	rules: { "color-no-hex": true },
};
