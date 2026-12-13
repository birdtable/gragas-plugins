import tseslint from "typescript-eslint";
import preset from "./gragas.eslint.config.js";

// The preset registers the plugin and names the files; it sets no parser. A project that lints TypeScript sets
// the TypeScript parser for those files itself, after the preset.
export default [...preset, { files: ["**/*.ts"], languageOptions: { parser: tseslint.parser } }];
