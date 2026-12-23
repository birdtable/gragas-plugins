export default [
  { files: ["**/*.js"], rules: { "no-debugger": "error", "no-var": "error" } },
  { files: ["scripts/**"], rules: { "no-var": "off" } },
];
