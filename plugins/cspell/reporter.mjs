// Placed by the plugin, and written by its build beside the shared settings file. cspell looks a reporter's package up
// from the working folder first, which in a check is the project and in a proof an example. So in a proof, where the
// run names this file, it takes the JSON reporter from the running cspell's own install and adds to the report the
// comments that hide words from a checked file. In a project's own run the shared settings file names it with the globs
// of the listed words, and it fails the run on such a comment in one of those files.
import { existsSync, readFileSync, realpathSync } from "node:fs";
import { createRequire } from "node:module";
import { join, relative, sep } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

// A comment that switches the check off, takes words or text out of it, or unflags a word with !. cspell reads the
// directive across a line break.
const directive = "\\b(?:c?spell(?:-?checker)?)::?";
const hiding = `${directive}\\s*(?:(disable)|ignore|include_?Reg_?Exp|(?:flag|forbid)(?:-?words?)?(?=[^\\n]*![\\p{L}\\p{N}]))`;

// The places of the hiding comments of a text. A waiver of one line is gragas's to judge, and it counts for the
// directive it follows, not for another on that line.
function hidden(text) {
  const out = [];
  for (const m of text.matchAll(new RegExp(hiding, "giu"))) {
    const after = text.slice(m.index + m[0].length).split("\n", 1)[0];
    const next = after.search(new RegExp(directive, "i"));
    const own = next < 0 ? after : after.slice(0, next);
    if (m[1] && /^-next-line\b.*\bgragas waiver\b/i.test(own)) continue;
    const before = text.slice(0, m.index).split("\n");
    out.push({ row: before.length, col: before.at(-1).length + 1 });
  }
  return out;
}

const name = "@cspell/cspell-json-reporter";

// The JSON reporter of the running cspell's install, or nothing. A project's own run needs none.
async function installed() {
  const tool = realpathSync(process.argv[1]);
  const dir = createRequire(tool)
    .resolve.paths(name)
    .map((folder) => join(folder, name))
    .find((folder) => existsSync(join(folder, "package.json")));
  if (!dir) return undefined;
  const entry = JSON.parse(readFileSync(join(dir, "package.json"), "utf8")).exports["."].import;
  return import(pathToFileURL(join(dir, entry)).href);
}

const real = await installed();

function report(args) {
  if (!real) throw new Error(`${name} is not installed beside ${realpathSync(process.argv[1])}`);
  const reporter = real.getReporter(...args);
  if (typeof reporter?.issue !== "function") return reporter;
  return {
    ...reporter,
    progress: (event) => {
      if (event.type === "ProgressFileComplete") {
        const uri = pathToFileURL(event.filename).href;
        for (const at of hidden(readFileSync(event.filename, "utf8"))) {
          reporter.issue({ text: "", uri, ...at, isFlagged: false, hides: true });
        }
      }
      reporter.progress?.(event);
    },
  };
}

function guard(lists) {
  // The shared settings file lies three folders below the project's root, and this file beside it.
  const root = fileURLToPath(new URL("../../..", import.meta.url));
  const listed = lists.map((glob) => new RegExp(glob));
  return {
    issue: () => {},
    progress: (event) => {
      if (event.type !== "ProgressFileComplete") return;
      const file = relative(root, event.filename).split(sep).join("/");
      if (!listed.some((glob) => glob.test(file))) return;
      for (const at of hidden(readFileSync(event.filename, "utf8"))) {
        console.error(`${file}:${at.row}:${at.col} - a cspell comment hides words in a file that has listed words: take it out`);
        process.exitCode = 1;
      }
    },
  };
}

export const getReporter = (...args) => (args[0]?.lists ? guard(args[0].lists) : report(args));
