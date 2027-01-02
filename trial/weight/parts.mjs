// A trial that is never merged: gives a made project's config files of its own to take in, 11 of them, which with the
// built file is the most the plugin follows; 102,830 bytes together or a little over, each spread into the config.
// usage: node parts.mjs <folder>
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const folder = process.argv[2];
const path = join(folder, "eslint.config.js");
const held = readFileSync(path, "utf8");
if (!held.includes("const made = [\n")) throw new Error("no made list to add to");

const count = 11;
const each = Math.ceil(102830 / count);
mkdirSync(join(folder, "eslint-parts"), { recursive: true });
const id = (i) => `p${String(i).padStart(2, "0")}`;
let total = 0;
for (let i = 0; i < count; i++) {
  const bans = [];
  const text = () => `export default [
  {
    files: ["src/area${i % 4}/**/*.{ts,tsx}"],
    rules: { "local/part": ["error", ...${JSON.stringify(bans, null, 2)}] },
  },
];
`;
  while (Buffer.byteLength(text()) < each) {
    const n = bans.length;
    bans.push({
      selector: `CallExpression[callee.name='part${i}x${n}'][arguments.length>=2]`,
      message: `Made ban ${i}.${n} of a made file: use the made primitive in place of this call, as the made catalogue says.`,
    });
  }
  total += Buffer.byteLength(text());
  writeFileSync(join(folder, "eslint-parts", `${id(i)}.js`), text());
}

const all = Array.from({ length: count }, (_, i) => i);
const imports = all.map((i) => `import ${id(i)} from "./eslint-parts/${id(i)}.js";\n`).join("");
const out =
  imports +
  held
    .replace("export default [...base, ...made];", () => `export default [...base, ...made, ${all.map((i) => `...${id(i)}`).join(", ")}];`)
    .replace("const local = { rules: Object.fromEntries([", () => 'const local = { rules: Object.fromEntries(["part",');
writeFileSync(path, out);
console.log(`parts: ${total} bytes in ${count} files, ${Buffer.byteLength(out)} bytes of eslint.config.js`);
