// Writes the trial's cases: node cases.mjs <out> <checker>. Each case is a folder with its files, .policies (name and
// patterns), .want (the run's exit code and how many findings the proof gives) and, for the proof, .fixtures.
import { mkdirSync, writeFileSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

const [out, checker] = process.argv.slice(2);
const { ENTRIES } = await import(pathToFileURL(path.resolve(checker, "check.mjs")));

const migrations = "migrations **/*.sql";
const tickets = "tickets **/*.md **/*.go **/*.js";

function write(name, findings, policy, files, proof = true) {
  const dir = path.join(out, name);
  for (const [file, text] of Object.entries({
    ...files,
    ".policies": `${policy}\n`,
    ".want": `${findings > 0 ? 1 : 0} ${findings}\n`,
    ...(proof ? { ".fixtures": `${Object.keys(files).join(" ")}\n` } : {}),
  })) {
    mkdirSync(path.dirname(path.join(dir, file)), { recursive: true });
    writeFileSync(path.join(dir, file), text);
  }
}

// postgres.migrations.5: what each case wants is what the check's entry extensions gives on it.
const sql = (name, text) => {
  const files = { "migrations/0002_ext.sql": text };
  const found = ENTRIES.extensions.run(new Map(), new Map(Object.entries(files))).length;
  write(`sql-${name}`, found, migrations, files);
};
sql("pair3-bad", "CREATE EXTENSION IF NOT EXISTS pgcrypto;\n");
sql("pair3-good", "ALTER TABLE orders ADD COLUMN id2 uuid DEFAULT gen_random_uuid();\n");
sql("check-dblink-and-wrapper", "SELECT * FROM dblink('x', 'y');\nCREATE SERVER s FOREIGN DATA WRAPPER w;");
sql("check-table-extension", "CREATE TABLE extension (server text);");
sql("check-table-dblink-jobs", "CREATE TABLE dblink_jobs (id int);");
sql("line-comment", "-- CREATE EXTENSION pgcrypto;\nSELECT 1; -- dblink('x')\n");
sql("block-comment", "/*\nCREATE EXTENSION pgcrypto;\n*/\nSELECT 1;\n");
sql("string", "SELECT 'x; CREATE EXTENSION pgcrypto; dblink(', E'a\\'; CREATE SERVER s';\n");
sql("dollar", "SELECT $$x; CREATE EXTENSION pgcrypto; $$;\nDO $body$ BEGIN; CREATE EXTENSION y; dblink('a'); END $body$;\n");
sql("quoted-name", 'SELECT 1 AS "x; create extension";\nCREATE TABLE "create" ("extension" int);\n');
sql("quoted-call", "SELECT \"dblink\"('x');\n");
sql("over-lines", "Create\n  /* why */\n  Extension\n\tpgcrypto\n;\n");
sql("after-a-backslash", "SELECT 'a' \\\nFROM t;\r\nCREATE FOREIGN DATA WRAPPER w;\r\n");
sql("two-in-one", "CREATE EXTENSION a; SELECT 1; SELECT DBLINK_EXEC('x');\n");

// agents.tickets.8: the check's two pairs, and what its reader of ids holds.
const row = (id, status, issue) => `| ${id} | ${status} | ${issue} | totals round down |`;
const register = (...rows) => `# Register\n\n| id | status | issue | what |\n|---|---|---|---|\n${rows.join("\n")}\n`;
const link = "https://example.test/issues/4";
const price = (id) => `package price\n\n// ${id}: rounds down.\nfunc Round(n int) int { return n }\n`;
const shop = (name, findings, rows, id, more = {}) =>
  write(`id-${name}`, findings, tickets, { "README.md": "# Shop\n\nSizes are UTF-8 bytes.\n", "docs/register.md": register(...rows), "price/price.go": price(id), ...more });
shop("pair1-bad", 1, [row("BUG-1", "open", link)], "BUG-7");
shop("pair1-good", 0, [row("BUG-1", "open", link), row("BUG-2", "closed", "")], "BUG-1", { "price/price_test.go": "package price\n\n// BUG-2 stays fixed.\n" });
shop("pair2-bad", 1, [row("BUG-1", "open", "")], "BUG-1");
shop("twice", 1, [row("BUG-1", "open", link), row("BUG-1", "closed", "")], "BUG-1");
shop("no-row-at-all", 1, [], "BUG-1");
shop("end-of-a-sentence", 1, [row("BUG-1", "open", link)], "BUG-1", { "a.md": "See BUG-9.\n" });
shop("part-of-a-word", 0, [row("BUG-1", "open", link)], "BUG-1", { "a.md": "v1.BUG-9 DEBUG-9 BUG-9b x-BUG-9 \\\n" });

// The cost: gragas's tracked files by count and size, and one line of 5 MB.
const line = '\tif err != nil { return fmt.Errorf("read %q: %w", name, err) } // BUG-1\n';
const many = { "docs/register.md": register(row("BUG-1", "open", link)) };
for (let i = 0; i < 8213; i++) many[`f/${i % 100}/f${i}.go`] = line.repeat(Math.floor(105_000_000 / 8213 / line.length));
write("cost-tickets-many", 0, tickets, many, false);
write("cost-tickets-one-line", 1, tickets, { "docs/register.md": register(row("BUG-1", "open", link)), "min.js": `${'var a="1";'.repeat(524288)}// BUG-7` }, false);
write("cost-migrations-one-line", 1, migrations, { "migrations/1.sql": `${"SELECT 'a', b FROM t; ".repeat(240_000)}CREATE EXTENSION x;` }, false);
