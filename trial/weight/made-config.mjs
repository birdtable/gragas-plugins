// A trial that is never merged: adds a made project's own rules and blocks to the sample's eslint.config.js.
// usage: node made-config.mjs <folder> <bytes to add to each printed config>
// The long lists sit under src/, as a project's own lists do, so they are in the config file and not in the
// config printed for a file at the root. The rules on every TypeScript file are in both.
import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const [folder, pad] = process.argv.slice(2);
const path = join(folder, "eslint.config.js");
const held = readFileSync(path, "utf8");
if (!held.includes("export default [")) throw new Error("no default export to add to");

const name = (prefix, i) => `${prefix}-made-rule-of-the-project-${String(i).padStart(3, "0")}`;
const names = [];
const rules = (prefix, count) =>
  Object.fromEntries(
    Array.from({ length: count }, (_, i) => {
      names.push(name(prefix, i));
      return [`local/${name(prefix, i)}`, "error"];
    }),
  );

const BLOCKS = 4;
const every = rules("every", 110);
const stories = rules("stories", 10);
const lists = Array.from({ length: BLOCKS }, (_, block) => {
  names.push(name("list", block));
  const entries = Array.from({ length: 320 / BLOCKS }, (_, i) => ({
    selector: `CallExpression[callee.name='made${block}x${i}'][arguments.length>=2]`,
    message: `Made ban ${block}.${i} of a made project: use the made primitive in place of this call, as the made catalogue says.`,
  }));
  return { files: [`src/area${block}/**/*.{ts,tsx}`], rules: { [`local/${name("list", block)}`]: ["error", ...entries] } };
});
names.push("pad");

const words = Math.ceil(Number(pad) / 240);
const added = `
const madeRule = { meta: { schema: false }, create: () => ({}) };
const local = { rules: Object.fromEntries(${JSON.stringify(names)}.map((rule) => [rule, madeRule])) };
const made = [
  { plugins: { local } },
  { languageOptions: { globals: { ...globals.node, ...globals.browser } } },
  { files: ["**/*.{ts,tsx}"], rules: ${JSON.stringify(every, null, 2)} },
  // storybook: the stories' own rules
  { files: ["**/*.stories.{ts,tsx,js}"], rules: ${JSON.stringify(stories, null, 2)} },
  ...${JSON.stringify(lists, null, 2)},
  ${words ? `{ files: ["**/*.{js,ts,tsx}"], rules: { "local/pad": ["error", { words: Array.from({ length: ${words} }, (_, i) => String(i).padStart(200, "w")) }] } },` : ""}
];

export default [...base, ...made];
`;
const out = held.replace("export default [", "const base = [") + added;
writeFileSync(path, out);
console.log(`made-config: ${Buffer.byteLength(out)} bytes of eslint.config.js, ${words} padding words`);
