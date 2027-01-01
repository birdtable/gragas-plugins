// Placed by the plugin. cspell looks a reporter's package up from the working folder first, which in a check is the
// project and in a proof an example. This file takes the JSON reporter from the running cspell's own install instead.
// It adds to the report the comments that hide words from a checked file, which cspell's report does not show.
import { existsSync, readFileSync, realpathSync } from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

const name = "@cspell/cspell-json-reporter";
const tool = realpathSync(process.argv[1]);
const dir = createRequire(tool)
  .resolve.paths(name)
  .map((folder) => join(folder, name))
  .find((folder) => existsSync(join(folder, "package.json")));
if (!dir) throw new Error(`${name} is not installed beside ${tool}`);
const entry = JSON.parse(readFileSync(join(dir, "package.json"), "utf8")).exports["."].import;

const real = await import(pathToFileURL(join(dir, entry)).href);

// A comment that switches the check off, or takes words or text out of it.
const hides = /\b(?:c?spell|spell-?checker)::?\s*(?:disable|ignore|includeRegExp)/i;
// A waiver of one line is gragas's to judge.
const waiver = /disable-next-line\b.*\bgragas waiver\b/i;

export const getReporter = (...args) => {
  const reporter = real.getReporter(...args);
  if (typeof reporter?.issue !== "function") return reporter;
  return {
    ...reporter,
    progress: (event) => {
      if (event.type === "ProgressFileComplete") {
        const uri = pathToFileURL(event.filename).href;
        readFileSync(event.filename, "utf8")
          .split("\n")
          .forEach((line, i) => {
            const at = line.search(hides);
            if (at >= 0 && !waiver.test(line)) reporter.issue({ text: "", uri, row: i + 1, col: at + 1, isFlagged: false, hides: true });
          });
      }
      reporter.progress?.(event);
    },
  };
};
