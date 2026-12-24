// The recording job does not install this plugin: its rule stands here by name.
const eslintComments = { rules: { "no-restricted-disable": { meta: { schema: false }, create: () => ({}) } } };

export default [{ plugins: { "@eslint-community/eslint-comments": eslintComments }, rules: {"@eslint-community/eslint-comments/no-restricted-disable": [2, "import-x/no-restricted-paths", "no-restricted-imports"], "no-restricted-globals": [2, "event"], "no-var": [2]} }];
