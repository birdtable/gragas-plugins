// node gate/record-why.mjs <mode> <strace file> <work folder> <config file>, on a trial branch alone and
// never landed. It reads an `strace -f -v -s 65536` trace of a gragas record.
//   behind: the config print's command line as gragas built it (environment names, no values), its exit
//           code, the bytes it wrote to stdout and its stderr whole.
//   replay: the same line again, outside the block.
//   denied: the calls that failed with EACCES, EPERM or ENOENT, the last 200.
import { spawnSync } from "node:child_process";
import { copyFileSync, mkdirSync, readFileSync } from "node:fs";
import path from "node:path";

const [mode, trace, work, config] = process.argv.slice(2);
const lines = readFileSync(trace, "utf8").split("\n");

const esc = { n: "\n", t: "\t", r: "\r", v: "\v", f: "\f", '"': '"', "\\": "\\" };
const decode = (s) =>
  s.replace(/\\(x[0-9a-f]{2}|[0-7]{1,3}|.)/g, (_, e) =>
    e[0] === "x" ? String.fromCharCode(parseInt(e.slice(1), 16)) : /^[0-7]/.test(e) ? String.fromCharCode(parseInt(e, 8)) : (esc[e] ?? e),
  );
const strings = (s) => [...s.matchAll(/"((?:[^"\\]|\\.)*)"/g)].map((m) => decode(m[1]));

if (mode === "denied") {
  const failed = lines.filter((l) => /= -1 (EACCES|EPERM|ENOENT)\b/.test(l));
  // A failed execve line holds the environment's values: only its program is shown.
  const shown = failed.map((l) => l.replace(/(execve\("(?:[^"\\]|\\.)*").*(= -1 .*)$/, "$1, ...) $2"));
  console.log(`record-why: ${failed.length} failed calls, the last ${Math.min(200, failed.length)} follow`);
  console.log(shown.slice(-200).join("\n"));
  process.exit(0);
}

let pid;
let cwd = work;
let argv;
let env;
let program;
let at = -1;
const folders = new Map();
for (const [i, l] of lines.entries()) {
  const dir = l.match(/^(\d+)\s+chdir\("((?:[^"\\]|\\.)*)"/);
  if (dir) folders.set(dir[1], decode(dir[2]));
  const m = l.match(/^(\d+)\s+execve\("((?:[^"\\]|\\.)*)", \[(.*?)\], \[(.*)\]/);
  if (!m) continue;
  const args = strings(m[3]);
  // The last start that did not fail: a start through a wrapper or a search of PATH comes before it.
  if (!args.includes("--print-config") || /= -1 E/.test(l)) continue;
  [pid, program, argv, env, at] = [m[1], decode(m[2]), args, strings(m[4]), i];
  cwd = folders.get(pid) ?? work;
}
if (!argv) {
  console.log("record-why: the trace holds no start of a config print");
  process.exit(0);
}

if (mode === "behind") {
  console.log("record-why: the command line, as gragas started it");
  console.log("  program: " + program);
  console.log("  arguments: " + JSON.stringify(argv));
  console.log("  folder: " + cwd);
  console.log("  environment names: " + env.map((e) => e.split("=")[0]).join(" "));
  const family = new Set([pid]);
  const open = new Map();
  let out = 0;
  let err = "";
  let end = "no exit seen";
  for (const l of lines.slice(at)) {
    const who = l.split(/\s+/)[0];
    if (!family.has(who)) continue;
    const child = l.match(/\b(?:clone3?|vfork)\b.*=\s*(\d+)\s*$/);
    if (child) family.add(child[1]);
    const write = l.match(/^\d+\s+writev?\((\d+), (.*)$/);
    if (write) {
      if (write[1] === "2") err += strings(write[2]).join("");
      if (l.endsWith("<unfinished ...>")) open.set(who, write[1]);
      else if (write[1] === "1") out += Math.max(0, Number(l.match(/=\s*(-?\d+)[^=]*$/)?.[1] ?? 0));
    }
    const done = l.match(/<\.\.\. writev? resumed.*=\s*(\d+)/);
    if (done && open.get(who) === "1") out += Number(done[1]);
    const exit = who === pid && l.match(/\+\+\+ (.*) \+\+\+/);
    if (exit) end = exit[1];
  }
  console.log(`record-why: behind the block: ${end}, stdout ${out} bytes, stderr ${err.length} bytes`);
  console.log(err);
  process.exit(0);
}

// replay: gragas removed its scratch folder, so the config is put back where the line names it, and every
// folder the environment names below that scratch folder is made again.
const named = argv[argv.indexOf("-c") + 1];
const scratch = path.dirname(named);
mkdirSync(scratch, { recursive: true });
copyFileSync(config, named);
const vars = Object.fromEntries(env.map((e) => [e.slice(0, e.indexOf("=")), e.slice(e.indexOf("=") + 1)]));
for (const v of Object.values(vars)) {
  if (!v.startsWith(path.dirname(scratch) + "/")) continue;
  try {
    mkdirSync(v, { recursive: true });
  } catch {
    // a file stands there
  }
}
mkdirSync(cwd, { recursive: true });
for (const extra of [[], ["--trace-exit", "--trace-warnings", "--trace-uncaught"]]) {
  const r = spawnSync(argv[0], [...extra, ...argv.slice(1)], { cwd, env: vars, encoding: "utf8", timeout: 60000, maxBuffer: 1 << 26 });
  console.log(`record-why: outside the block ${extra.join(" ")}: exit ${r.status}, signal ${r.signal}, ${r.error?.message ?? ""} stdout ${(r.stdout ?? "").length} bytes, stderr ${(r.stderr ?? "").length} bytes`);
  console.log(r.stderr ?? "");
}
