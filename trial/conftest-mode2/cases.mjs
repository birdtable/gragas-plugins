// Writes the trial's cases: node cases.mjs <out> <checker>. Each case is a folder with its files, .policies
// (name and patterns), .want (the run's exit code) and .fixtures (what the proof is given).
import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

const [out, checker] = process.argv.slice(2);
const { check } = await import(pathToFileURL(path.resolve(checker, "check.mjs")).href);

const workflows = "release **/.github/workflows/*.yml **/.github/workflows/*.yaml";
const ports = "ports **/*.reads.json **/*.schema.json";
const licences = "licences **/pnpm-licences.json **/pnpm-lock.yaml **/package.json";

function write(name, want, policies, files, proof = true) {
  const dir = path.join(out, name);
  for (const [file, text] of Object.entries({
    ...files,
    ".policies": `${policies.join("\n")}\n`,
    ".want": `${want}\n`,
    ...(proof ? { ".fixtures": `${Object.keys(files).join(" ")}\n` } : {}),
  })) {
    mkdirSync(path.dirname(path.join(dir, file)), { recursive: true });
    writeFileSync(path.join(dir, file), typeof text === "string" ? text : JSON.stringify(text, null, 2));
  }
}

// supply.release.2
const job = (steps, more = "") => `${more}    runs-on: ubuntu-latest\n    steps:\n${steps.map((s) => `      - ${s}\n`).join("")}`;
const flow = (jobs) => `on:\n  push:\n    branches: [main]\njobs:\n${jobs}`;
const compare = "run: gorelease -base=latest";
const tag = 'run: git push origin "refs/tags/$TAG"';
const two = (a, b, more) => flow(`  api:\n${job([a])}  tag:\n${job([b], more)}`);
const at = ".github/workflows/release.yml";
for (const [name, want, text] of [
  ["release-good-needs", 0, two(compare, tag, "    needs: api\n")],
  ["release-good-two-steps", 0, flow(`  tag:\n${job([compare, tag])}`)],
  ["release-good-through", 0, flow(`  api:\n${job([compare])}  mid:\n${job(["run: echo"], "    needs: [api]\n")}  tag:\n${job([tag], "    needs: [mid]\n")}`)],
  ["release-good-no-tag", 0, two(compare, "run: echo", "")],
  ["release-bad-no-needs", 1, two(compare, tag, "")],
  ["release-bad-order", 1, flow(`  tag:\n${job([tag, compare])}`)],
  ["release-bad-no-compare", 1, two("run: go test", tag, "    needs: api\n")],
  ["release-bad-always", 1, two(compare, tag, "    needs: api\n    if: always()\n")],
  ["release-bad-may-fail", 1, two(`${compare}\n        continue-on-error: true`, tag, "    needs: api\n")],
  ["release-bad-gh", 1, two(compare, 'run: gh release create "$TAG"', "")],
]) {
  write(name, want, [workflows], { [at]: text });
}
// A file no policy names, which no parser reads, changes nothing.
write("mode-not-named", 0, [workflows], { [at]: two(compare, tag, "    needs: api\n"), "tsconfig.json": "{ // c\n}\n" }, false);
write("mode-named-broken", 1, [workflows], { [at]: "jobs: [\n" }, false);

// arch.ports.7
const schema = {
  $ref: "#/$defs/Reply",
  $defs: {
    Reply: { type: "object", required: ["items", "user"], properties: { items: { type: "array", items: { $ref: "#/$defs/Item" } }, user: { allOf: [{ $ref: "#/$defs/Named" }] }, note: { type: "string" } } },
    Item: { type: "object", required: ["id", "next"], properties: { id: { type: "string" }, next: { $ref: "#/$defs/Item" }, extra: { type: "string" } } },
    Named: { type: "object", required: ["name"], properties: { name: { type: "string" } } },
  },
};
for (const [name, want, fields, optional = []] of [
  ["ports-good", 0, ["user.name", "items[].id", "items[].next.next.id"]],
  ["ports-good-excepted", 0, ["items[].extra"], ["items[].extra"]],
  ["ports-bad-renamed", 1, ["user.fullName"]],
  ["ports-bad-deep", 1, ["items[].next.next.gone"]],
  ["ports-bad-optional", 1, ["note"]],
  ["ports-bad-empty", 1, []],
]) {
  write(name, want, [ports], { "web/api.reads.json": { schema: "api.schema.json", fields, optional }, "api/api.schema.json": schema });
}

// supply.licences.2: the verdict wanted is the one the rulebook's own check gives.
const lock = (more = "", snapshots = "  x@1.0.0: {}\n") => `lockfileVersion: '9.0'\n\nimporters:\n\n  .: {}\n${more}\nsnapshots:\n\n${snapshots}`;
let n = 0;
function licence(label, list, manifest = {}, lockText = lock()) {
  const files = { "pnpm-licences.json": JSON.stringify(list), "pnpm-lock.yaml": lockText, "package.json": JSON.stringify(manifest) };
  const result = check({
    entries: [{ entry: "spdx", options: { today: "2026-12-22" }, made: { all: { path: "pnpm-licences.json", text: files["pnpm-licences.json"] } } }],
    files: { "pnpm-lock.yaml": lockText, "package.json": files["package.json"] },
  });
  const want = result.findings.length + result.notJudged.length > 0 ? 1 : 0;
  write(`licences-${String(++n).padStart(2, "0")}-${label}`, want, [licences], files);
}
for (const text of [
  "MIT", "(MIT OR GPL-3.0-only)", "MIT AND ISC", "MIT AND GPL-3.0-only", "(MIT OR GPL-3.0-only) AND ISC", "Unknown", "UNLICENSED",
  "MIT OR see the file", "MIT OR Apache-2.0 WITH LLVM-exception", "SEE LICENSE IN LICENSE", "(MIT OR see the file)", "GPL-3.0-only",
  "LGPL-3.0-only", "((MIT))", "MIT OR", "Apache-2.0 WITH LLVM-exception", "unknown OR MIT", "(MIT) OR (ISC)", "MIT or ISC",
]) {
  licence("text", { [text]: [{ name: "x" }] });
}
const here = { MIT: [{ name: "here" }, { name: "@scope/real" }] };
licence("empty-tree", {});
licence("error", { error: { code: "x" } });
licence("no-name", { MIT: [{}] });
licence("declared", here, { dependencies: { here: "1" } });
licence("not-installed", here, { devDependencies: { gone: "1" } });
licence("alias", here, { dependencies: { other: "npm:@scope/real@1" } });
licence("alias-gone", here, { dependencies: { here: "npm:gone@1" } });
licence("workspace", here, { dependencies: { ours: "workspace:*", near: "link:../n" } });
licence("optional", here, { optionalDependencies: { "win-only": "1" } }, lock("", "  win-only@1.0.0:\n    optional: true\n"));
licence("optional-and-not", here, { dependencies: { both: "1" } }, lock("", "  both@1.0.0:\n    optional: true\n\n  both@2.0.0: {}\n"));
licence("old-lock", here, {}, "lockfileVersion: '6.0'\n");
licence("no-importers", here, {}, "lockfileVersion: '9.0'\n");
licence("no-manifest", here, {}, lock("\n  web: {}\n"));
licence("two-documents", here, { dependencies: { gone: "1" } }, `---\nlockfileVersion: '9.0'\nimporters:\n  .: {}\n---\n${lock()}`);
// The list is [] and so is not in the input at all.
write("mode-list-empty-array", 1, [licences], { "pnpm-licences.json": "[]", "pnpm-lock.yaml": lock(), "package.json": "{}" });

// What the input looks like: the key on, and documents after separators written otherwise.
const probe = "probe **/*.yml";
for (const [name, text] of [
  ["probe-on", "on: push\n"],
  ["probe-two", "a: 1\n---\nb: 2\n"],
  ["probe-separator-comment", "a: 1\n--- # note\nb: 2\n"],
  ["probe-separator-space", "a: 1\n--- \nb: 2\n"],
  ["probe-mixed-ends", "a: 1\r\nc: 3\n---\nb: 2\n"],
]) {
  write(name, 1, [probe], { "f.yml": text }, false);
}

// All three policies together.
write("all-three", 1, [workflows, ports, licences], {
  [at]: two(compare, tag, "    needs: api\n"),
  "web/api.reads.json": { schema: "api.schema.json", fields: ["user.name"] },
  "api/api.schema.json": schema,
  "pnpm-licences.json": JSON.stringify(here),
  "pnpm-lock.yaml": lock(),
  "package.json": JSON.stringify({ dependencies: { gone: "1" } }),
});
// A policy whose patterns name no file, beside another's.
write("mode-none-named", 0, [workflows, ports], { [at]: two(compare, tag, "    needs: api\n") }, false);

// The cost: a large project, and one named JSON file of 5 MB.
const big = {};
for (let i = 0; i < 3000; i++) {
  big[`p${i % 50}/.github/workflows/f${i}.yml`] = two(compare, tag, "    needs: api\n");
}
write("cost-many", 0, [workflows], big, false);
write("cost-5mb", 0, [ports], {
  "a.reads.json": { schema: "big.schema.json", fields: ["a"] },
  "big.schema.json": { type: "object", required: ["a"], properties: { a: { type: "string", description: "d".repeat(5_000_000) } } },
}, false);
