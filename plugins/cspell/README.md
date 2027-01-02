# cspell

The cspell plugin is written on the SDK's `plugin` package, for the `source` and `prose` targets. cspell prints no
effective config, so the plugin reads the project's data config itself (`.json`, `.jsonc`, `.yaml`, `.yml`, with
`cspell` in the name) and the project files it names by `import`, one level deep, laid together as cspell lays them.
An import of a published `@cspell/dict-*/cspell-ext.json` passes, and since it can turn
dictionaries on, the entry lists it under `import` and the built file writes it back. It refuses a JavaScript config or import, any
other package import, a path that leaves the project, and a dictionary at a web address. It
reads keys by an allowlist: a key is carried in the entry, or is listed in `config.go` with why it cannot weaken the
check, or is refused, and so is a key the plugin does not know. The refused ones are `reporters`, `usePnP`,
`pnpFiles`, `overrides`, `languageSettings`, `features` and `failFast`. A config of this tool can load code, so the manifest says `config_loads_code`.

No config that passes writes a file: the run passes `--no-cache`, and `reporters` is refused. A config can hide a word
from the check: by accepting words (`words`, `userWords`, `ignoreWords`, `dictionaries`, an imported
`@cspell/dict-*` package, `allowCompoundWords`, `ignoreRegExpList` and the like) or by checking less
(`includeRegExpList`, `maxNumberOfProblems`, `maxDuplicateProblems`, `minWordLength` and the like). The entry shows
each of these, in its options or under `import`. A config that turns the check off (`enabled`) or that ignores a named
file (`ignorePaths`) hides words from the project's own cspell; a run of this plugin over such a file did not run. A
`cspell:` or `spell-checker:` comment in a checked file hides words too, by `disable`, `ignore`, `words` and the like,
and no entry shows it.

cspell has no id for a check, so there is one entry, `language`, whose value is the language the words are checked
against (`en-GB`) and whose options are the settings that shape the check. A finding is one word, keyed `language`.
`build` writes `shared.cspell.jsonc`, which the project's own config names by `import`, adding its own words. The line
goes into the config cspell finds at the root, else into a new `cspell.json`. cspell reads one setting for every file, so
what a rule asks of some folders or files only, and the warning level, are named as not done. A config that imports the
built file has it read before the run.

A rule on trial fails a run like any other, and is named as not done.

## Words listed for some files

A rule may list words for some files alone: an entry `flagWords/<name>` with the options `files`, globs from the
project's root with a `/` (`**/*.go`), and `words`. `build` writes it as an override of the built file, cspell adds the
lists of two entries that hold in one file, and a listed word is a finding of each entry that lists it there. The
project's own `overrides` stay refused.

cspell takes a listed word in any case, and one word inside a longer name (`util` in `myUtil` and `util_x`). A listed
word with a dash, a `_` or a capital inside is found as it is written, not inside a longer name. It finds no name of two
words, so `build` refuses one.

A comment that switches the check off, takes words or text out of it or unflags a word (`cspell:disable`, `ignore`,
`includeRegExp`, `flag !word`, and the `spell-checker:` forms) hides listed words too, so in a file that has them it is a
finding. A `disable-next-line` with a gragas waiver is gragas's to judge. `compare` says a project's config is weaker
where `ignoreWords`, a `!word`, `ignorePaths`, `maxFileSize` or the like takes a listed word out.

`build` also writes `gragas-reporter.mjs` beside the shared settings file, and with lists the settings file names it, so
the project's own `cspell lint` fails on such a comment too.

A `build` that cannot add the import line, or whose language entry is off, names each list's rule as not done.

`compare` ranks each setting of the project's config, and of the files it imports, against the entry. Words and
dictionaries of the project's own are listed as its own. What takes words out of the check, such as `ignorePaths`,
`ignoreRegExpList` or a longer `minWordLength`, is weaker. Every variety of the entry's language holds it, `en`,
`en-US` and `en-GB` alike: a name's form says its language, and the line says which the project runs. Another
language, in its place or beside it, is weaker. A setting that cannot be ranked, such as a language named in another
form, is named as not compared. On a disk that keeps letter case, a config named `.cSpell.json` or `cSpell.json` is
not compared yet.

A run names each fixture by `--file`, so a file the config ignores is passed over. cspell exits 0 then, so a run whose
report does not count every fixture as read, or calls one skipped, did not run: a config with `enabled: false` too. A dictionary package a config imports
(`@cspell/dict-*/cspell-ext.json`) is not read by the plugin. The report is that of
`@cspell/cspell-json-reporter`, which cspell depends on. cspell looks a reporter's package up from the working folder
first, so a run places `gragas-reporter.mjs` and names that: it takes the package from the running cspell's own install,
never from the folder that is checked. The recording is the config round of cspell 10.4.0 over no file, in
the layout `gragas plugin record` writes.

## Setting cspell up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install cspell in a folder of its own outside every project, at a version in the plugin's
range (`>=10.4.0 <11.0.0`):

```sh
npm install --prefix /home/me/tools/cspell cspell@10.4.0
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "cspell@10.4.0": "/home/me/tools/cspell/node_modules/.bin/cspell"
    }
  }
}
```

To name it for every project, write the `cspell@10.4.0` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
