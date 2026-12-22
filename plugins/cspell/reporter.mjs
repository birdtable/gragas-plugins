// Placed by the plugin. cspell looks a reporter's package up from the working folder first, which in a check is the
// project and in a proof an example. This file takes the JSON reporter from the running cspell's own install instead.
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

export const { getReporter } = await import(pathToFileURL(join(dir, entry)).href);
