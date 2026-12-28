export default {
	extends: ["html-validate:recommended"],
	rules: {
		"no-inline-style": "warn",
		"no-raw-characters": ["warn", { relaxed: true }],
		"void-style": "off",
	},
};
