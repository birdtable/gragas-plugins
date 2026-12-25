export default [
  {
    files: ["**/*.js"],
    rules: {
      "no-var": "error",
      "no-debugger": "error",
      "no-restricted-syntax": ["error", { selector: "ForInStatement", message: "[book/for-in] Use Object.keys." }],
    },
  },
];
