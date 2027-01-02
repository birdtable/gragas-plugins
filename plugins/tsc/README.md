# tsc

The TypeScript compiler plugin, the SDK's `declarative` one over `adapter.yaml`, for TypeScript 6.0.3 and later, below
7.1.0. It extends: the project's `tsconfig.json` holds `"extends": "./.gragas/presets/tsc/tsconfig.json"`, the line
`build` gives, and the installed build is read from the package's `package.json` through the manifest's `locate`. The manifest's answer is held by `answers_test.go`.

An entry is a member of `compilerOptions`, keyed by the option's name. The plugin reads the effective options from
`tsc --showConfig -p` on a config the plugin places beside the project's, `gragas-showconfig.json`, which extends it and
names one empty file, so that an `include` that matches nothing where the config is read does not stop tsc. A run is `tsc -p <fixtures> --pretty false`; where the fixtures are source files, as
in `gragas prove`, it is `tsc -p` on the config that was sent, and a request without exactly one is refused. An
example for tsc holds source files alone: a folder or a tsconfig beside them is refused. tsc's exit codes 0, 1 and 2
count as a run. A finding is a diagnostic line that names a file, a line and a column, `path(line,column): error
TSnnnn: message`. The answer is that the tool did not run, with the line, where a line holds `error TSnnnn:` and is
not read as a finding, such as a diagnostic that names no file; and where tsc exits 1 or 2 and no finding is read.

Each entry says in `except` where the project's own `include`, `files` and `exclude`, as tsc resolves them over
`extends`, leave files out, and no option holds there. A folder named alone means all below it. Only TypeScript's
endings are named, and JavaScript's only with `allowJs` or `checkJs`: a `.js` file without one still counts as run.
`node_modules`, the compiler's output folders and `.gragas` are no difference. An exception is partial, naming the
setting, where gragas's globs cannot say a pattern, and for `files` without `include`, since what those files import
is checked too.

**A second tsconfig is not read**, and `check` says so: where the config's folder holds a `tsconfig*.json` that is
neither `tsconfig.json` nor a base of it, and something is left out, the exception is partial and names the file. One
in another folder is not seen. Also not seen: a file left out by `include` or `exclude` that a checked file imports is
still checked, though the exception leaves it out.

**Hidden files are said too.** tsc's wildcards skip a hidden file or folder, so those with a TypeScript ending are an
exception, unless `include` or `files` names them by their dot. JavaScript's endings are not in it, since the placed
files below `.gragas/` would be reached: a skipped hidden `.js` file counts as checked. The exception is partial where
the hidden names could not all be read. To TypeScript 7 only a dot names a hidden file: `*.*` does not take it. The `files` of a base from a package are not read: where something is left
out and no `include` stands, the exception is partial and names that base. Where no `include` stands and nothing else
is left out, a package base with `files` leaves out the whole project, and the plugin does not see it.

A source below the output folder is left out and not said where no `include` stands, since tsc's own `exclude` holds
that folder then. With an `include`, only the JavaScript and declarations the compiler writes there are no difference.

It refuses:

- a config path that is not a plain relative path inside the project, and a config file that is not JSON;
- a config file sent without its bytes, as one of more than 1 MiB is;
- a config, or a base, that is not a JSON object once comments and trailing commas are read past (a run reads no
  base, and refuses a config it cannot read too), and a key that stands twice at the top of one;
- an `extends` of an absolute path as tsc takes one (a first `/` or `\`, or a drive such as `C:`), a package name
  with `..` in it, an `extends` that holds a `:` (a URL form), an `extends` of a file outside the project or of a glob, a file more than two bases
  behind the config, and a base that is not a tracked file. A base of the project, by a path from the config (`./`,
  `../`), is read with the config, and is held to these refusals too. It is asked for by its path as written and then
  with `.json` after it, as tsc tries them, in the config's folder and outside it. An `extends` of a package
  name is let through, and so in a run is the line `build` asks for, to the built file of the config's own folder.
  Case 23 shows tsc reading a base so placed;
- `references` in a run, since each one is another project; a config read takes them;
- in a config read, an empty `files` in a config that extends and references nothing, as tsc does (TS18002), and a
  config or a base named `gragas-showconfig.json` or `gragas-showconfig.ts`;
- `compilerOptions.plugins`, which is code the run would load.

A preset also refuses `noCheck`, `composite`, `tsBuildInfoFile`, `generateTrace`, `generateCpuProfile` and
`listFilesOnly` set to anything but `false` or `null`, in any letter case.

A run passes `--noEmit`, `--noCheck false`, `--incremental true`, `--tsBuildInfoFile` in the scratch folder and
`--generateTrace null`, which win over the config and its bases: the project gets no output, build info or trace file.
`composite` stays as the config has it, with the errors it turns on. `skipLibCheck` stays too, and leaves out every
error in a `.d.ts` file.

The `extends`, `references` and `plugins` lines are read by their exact names, from JSON with comments and trailing
commas, a `//` comment ending where tsc ends a line. A config that is lenient in another way (single quotes, a name
with none) is refused.

One form is read from another file than tsc would read in the project: `"extends": "./base"` where `base.json` is
tracked and a file or link named `base`, with no ending, stands beside it untracked. tsc takes `base` first; only
`base.json` is placed, and nothing says so.

## TypeScript 7

`tsc --showConfig` of 7 prints a config it does not take, with what is wrong left out, and exits 0. So at 7 the config is
read by a second run too, `tsc -p` on the placed config with `--noEmit --listFilesOnly`, and where that one fails the
read fails with what it says. A `null` for `include`, `exclude` or `files` unsets a base's at 7, and not at 6.
Recorded at 6.0.3 and 7.0.2.

## Comments

`comments` lists the directives `tsc` reads: `@ts-ignore` and `@ts-expect-error`, which silence the first line below
them that is neither blank nor a `//` comment, and `@ts-nocheck` at the top of a file, which silences all of it. A
comment is listed with its own line and the last line it silences. Its own line is not silenced. Strings and regular expressions are not
told from code, so a directive inside one is listed too. A block comment is listed by its last line, the one tsc reads,
and a text past 4096 bytes is cut. The forms are held to TypeScript 6.0.3. TypeScript 7 reads no
directive after a non-breaking space, so one written so is listed and silences nothing.

## Report

`report` counts the diagnostics of the project's own run. Make it with the line `gragas` prints for the run, the one
over `tsc.shown.rsp` where there is one (`wiring.run_line_shown`, else `wiring.run_line`), with two flags more:

```sh
node_modules/.bin/tsc --noEmit @<tsc.shown.rsp> --pretty false --extendedDiagnostics > tsc.txt
```

Where there is only `wiring.run_line`, add `--incremental false` too, and with `composite` also `--composite false`: a
run answered from its `.tsbuildinfo` checks no types. Start it at the repository's root: the report names files from the
folder it was started in.

A diagnostic does not say which option found it, so every one counts under the entry `strict`, and with that under each
rule of it. The count is by file: an error that moves to another file is one more there. Files below `.sst/` and
`node_modules/` are not counted.

An error, never a count: a report that does not end in the block `--extendedDiagnostics` writes (`tsc` did not run, or
the report is cut) or holds two runs, one of `Files: 0`, one with colour codes, a diagnostic with no file, one on a
`.json` file or `TS6379` (the config is at fault, and `tsc` shows no other), a file outside the project, and a block
with no `Check time:` line: `tsc` checked no types, as with a syntax error, which leaves out every type error.

What a report cannot tell, so it passes with a lower count:

- which options it was made with: a run without the strictest ones finds less.
- `.sst/` that is not there while `sst.config.ts` is: the types it holds are missing.

## What works today

- `gragas check` reads the `tsconfig.json` at the repository's root, and in a package below it, through this plugin and
  compares the options it sets with the rules that bind tsc.
- `build` writes one `tsconfig.json` for each package's folder, which that package's own `tsconfig.json` extends.
- `gragas prove` runs the rules' example pairs with a file written from their entries. If it says that it leaves the tool out, name the
  level with `--level`.
- `gragas plugin record` records a run of the tool.

## What `build` refuses of an entry

An entry's key is a compiler option of TypeScript 6.0.3 that a tsconfig can set; `options.txt` lists them, from the
compiler's `optionDeclarations`, and moves with the pin. Any other key is refused by name, whether it is misspelled,
limited to the command line, or added by a newer TypeScript. At 7 an option it removed
is refused too (`baseUrl`, `outFile`, `downlevelIteration` and the others of `options.go`), and so is a value it removed, as `target` `ES5` or `esModuleInterop` `false`. An entry with options of its own is refused too: a
compiler option is its value alone. `tsc --showConfig` never prints `all`, `init`, `pretty`, `project` or `version`
back, so an entry for one of these five is written and never shown.

## The built files

`build` writes a `tsconfig.json` for each package and gives the line that extends it. A compiler option holds for every
file of one tsconfig, and `not_done` names each rule that this leaves short: an entry's `files` or `exempt`; an option
of a package that reaches the files of a package below it, which the upper `tsconfig.json` takes in; and a level or a
value decided for a folder below a package's.

Below the repository's root the line climbs to `.gragas/` (`../../.gragas/...`). A config read takes files by their
paths from the root: a base above the config's folder is read by its name, and the built file is the one gragas's lock
names, so such a `tsconfig.json` is read for its rules.

`compare` reads the text of each of the project's configs and no print of `tsc`: each `compilerOptions` member a config
sets is held to the entries of the package whose folder it lies in, at its line. An option a config does not set gives
nothing there; what is in effect, over every `extends`, is judged when gragas reads the config for its entries. A changed value goes to the entries that
hold its rule; `not_done` names a rule that shares the option, and a change no entry holds.

A rule on trial fails as an error, since a compiler option has no warning level, and is named under `not_done`.

A rule at report is in no built file: its option is said there neither on nor off, so the built file does not change
what the project's own run says of it, save where another rule holds the option on, or a rule left out turns it off (by
its own name, or through `strict`): `not_done` says both. A rule that is also left out counts as left out. For each
package that has one, or a value that waits for a person, `build` writes `tsc.shown.rsp`, which `gragas` prints a line
to run: `tsc --noEmit @<that file>`. A rule left out of a whole package asks for nothing in it: its option stands
there only where another rule needs it. One left out in a folder below alone still counts for the package, and
`not_done` names the folder. The file names the package's `tsconfig.json` and sets the options over it, so the run
reads the files the project's own run reads, and **it also reports what the project already reports**, since `tsc`
cannot run some options alone. A rule at report in a folder below a package is run on the whole package. A config that
holds only `references` reads no file in either run. `paths`, `plugins` and `rootDirs`, and `composite` and the
`disable*` options at `true`, `tsc` takes in a config alone: `not_done` names them.

Some values stand in no response file and are named under `not_done` too: one that `tsc` would split in two or read as
an option (a control character, a double quote, a leading `-`, the word `null`), one that is not of the option's kind,
and any value of `all`, `init`, `project`, `version` or an option that switches a check off or writes a file.

## A package's own tsconfig

`node_modules/.bin/tsc --noEmit` reads the `tsconfig.json` at the root and no other. Where that one leaves a package
out, the package's config is run by `node_modules/.bin/tsc --noEmit -p <its tsconfig.json>`
(`wiring.run_line_config`), which `gragas` prints after the first line for each package that has one.

## Setting TypeScript up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install TypeScript in a folder of its own outside every project, at a version in the plugin's
range (`>=6.0.3 <7.1.0`):

```sh
npm install --prefix /home/me/tools/tsc typescript@6.0.3
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "tsc@6.0.3": "/home/me/tools/tsc/node_modules/.bin/tsc"
    }
  }
}
```

To name it for every project, write the `tsc@6.0.3` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
