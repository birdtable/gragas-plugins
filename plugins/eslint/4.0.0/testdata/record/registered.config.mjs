import react from "@eslint-react/eslint-plugin";
import vitest from "@vitest/eslint-plugin";
import tseslint from "typescript-eslint";

export default [
  {
    files: ["**/*.{ts,mts,cts,tsx}"],
    languageOptions: { parser: tseslint.parser, parserOptions: { ecmaFeatures: { jsx: true } } },
  },
  {
    files: ["**/*.{js,mjs,cjs,ts,mts,cts,jsx,tsx}"],
    plugins: { vitest, "@eslint-react": react },
    rules: {
      "vitest/no-focused-tests": "error",
      "vitest/unbound-method": "error",
      "@eslint-react/no-array-index-key": "error",
      "@eslint-react/no-leaked-conditional-rendering": "error",
    },
  },
];
