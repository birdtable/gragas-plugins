# stylelint

The plugin for [Stylelint](https://stylelint.io) 18, from 18.2.0.

- `entries` reads `stylelint --print-config` for one `.css` probe file. A rule's key is its name, as a report's
  `warnings[].rule` carries it (`color-no-hex`). A rule set to `null` is an entry that is off.
- `findings` reads the JSON formatter's report, written with `--output-file`. A file Stylelint ignored, a rule
  option it refused, a parse error and a fixture the report does not name each end the run as not run.
- A run prints the config first, and ends as not run where it sets `quiet`, `fix` or `cache` (or another key that
  hides a finding), or could not be printed.
- `preset` writes `stylelint.config.mjs`, which a project's config takes with `extends`.

A Stylelint config may be JavaScript, so the manifest says `config_loads_code`.

## One setting, several rules of a book

`declaration-property-value-disallowed-list` and `declaration-property-value-allowed-list` are each one object of
properties and their values. An entry with a key `<rule>:<name>` owns a part of it: its `value` is that object with its
own properties, and it names its rule ids.

- The preset merges the parts into the one setting and writes the setting's `message`, which lists each name, its rule
  ids and its properties. A finding carries that message and goes to the names that list its property.
- A read gives the named entries back from the message. A property that no name lists stays under the rule's own key.
- One property stated with two values is refused, naming both entries, and so are parts with two severities, a part
  beside the rule set whole, and a part with options.
- A part that is off is left out, and so is a part on trial beside an enforced one, each with a note.
- A waiver comment disables the whole Stylelint rule, so it takes the rule's name, without the part's.

`reportDescriptionlessDisables` is an entry too: it has no value, and reports a disable comment with no description.

## Not covered

- A rule whose secondary options hold a function (a JavaScript config) loses it in `--print-config`, so the entry
  doesn't show it.
- An override of the project's config that sets or switches off a rule is refused, naming the rule; one that only gives a
  `customSyntax` passes. A JavaScript config is read as text: wherever the word `overrides` stands in it, a comment
  too, what follows must be a list written in place, whose objects give `files`, `name` and `customSyntax` as literal
  text, or the config is refused.
- A JavaScript config that spreads, or builds itself from a package, with no word `overrides` in its own text, is not
  seen: what that package overrides is read as it applies to the `.css` probe alone. A key built or escaped in
  JavaScript (`"over" + "rides"`, or a `\u` escape) has no such word in the text either, and a spread written after an
  `overrides` list (`...shared`) replaces that list with the package's, which is not seen.
- Overrides of a shared config it extends are read as they apply to the `.css` probe alone.
- `entries` refuses `quiet`, `fix`, `cache`, `configurationComment`, `languageOptions`, `referenceFiles` and a top key it
  does not know: each changes what is reported or written and stands in no entry. A `false` `quiet`, `fix` or `cache`
  passes, and so do `customSyntax` and the `report*` keys: the latter only add findings, about disable comments.
- `cache` writes `.stylelintcache` in the run's working folder; `cacheLocation` and `cacheStrategy` pass, being read from
  the command line alone.
- `validate` passes: whether Stylelint reads `validate: false` from a config is not settled.
- A JavaScript config is code: one that answers the print and the run differently is not seen.
- A fixture whose name holds a brace is refused, and so is the key `__proto__` anywhere in what `preset` writes.
- A config that imports a file by a relative or absolute path is refused.
- A rule of a Stylelint plugin (`scope/name`) is not written into the preset.
