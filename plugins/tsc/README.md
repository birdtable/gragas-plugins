# tsc

The TypeScript compiler plugin, the SDK's `declarative` one over `adapter.yaml`, for TypeScript 6.0.3 and later, below
7.0.0. It extends: the project's `tsconfig.json` holds `"extends": "./.gragas/presets/tsc/tsconfig.json"`, the line
`build` gives, and the installed build is read from the package's `package.json` through the manifest's `locate`. The manifest's answer is held by `answers_test.go`.

An entry is a member of `compilerOptions`, keyed by the option's name. The plugin reads the effective options from
`tsc --showConfig -p` on a config the plugin places beside the project's, `gragas-showconfig.json`, which extends it and
names one empty file, so that an `include` that matches nothing where the config is read does not stop tsc. A run is `tsc -p <fixtures> --pretty false`; where the fixtures are source files, as
in `gragas prove`, it is `tsc -p` on the config that was sent, and a request without exactly one is refused. An
example for tsc holds source files alone: a folder or a tsconfig beside them is refused. tsc's exit codes 0, 1 and 2
count as a run. A finding is a diagnostic line that names a file, a line and a column, `path(line,column): error
TSnnnn: message`. The answer is that the tool did not run, with the line, where a line holds `error TSnnnn:` and is
not read as a finding, such as a diagnostic that names no file; and where tsc exits 1 or 2 and no finding is read.

A file that the project's own tsconfig leaves out (`include`, `files` or `exclude`, or a `.js` file without
`allowJs`) still counts as run: the plugin cannot tell that the file was not read.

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
limited to the command line, or added by a newer TypeScript. An entry with options of its own is refused too: a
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

## Setting TypeScript up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install TypeScript in a folder of its own outside every project, at a version in the plugin's
range (`>=6.0.3 <7.0.0`):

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
