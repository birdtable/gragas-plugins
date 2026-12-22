// The preset's text for the one entry @eslint-react/no-missing-key, as preset.go writes it.
import eslintReact from "@eslint-react/eslint-plugin";
import tseslint from "typescript-eslint";

export default [
  {
    "files": ["**/*.{js,mjs,cjs,ts,mts,cts,jsx,tsx}"],
    "languageOptions": { "parser": tseslint.parser }
  },
  {
    "files": ["**/*.{jsx,tsx}"],
    "languageOptions": { "parserOptions": { "ecmaFeatures": { "jsx": true } } }
  },
  {
    "files": ["**/*.{js,mjs,cjs,ts,mts,cts,jsx,tsx}"],
    "plugins": { "@eslint-react": eslintReact },
    "rules": { "@eslint-react/no-missing-key": "error" }
  }
];
