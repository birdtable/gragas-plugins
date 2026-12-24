export default [
  { files: ["**/*.js"], rules: { eqeqeq: ["error", "always"], "no-debugger": "error", "no-var": "error" } },
  { files: ["scripts/**"], rules: { eqeqeq: "off", "no-var": "off" } },
  { files: ["packages/*/**"], rules: { "no-debugger": "off" } },
];
