# Changelog of the dependency-cruiser plugin

## 3.0.1

Update from 3.0.0.

**Changed**

- A config that names `builtInModules` or sets `babelConfig` is refused: take the key out.
- A run ends as not run where the report marks a module as one of Node's own that is not in the plugin's list of
  Node 22's module names, and where a fixture has an extension the tool does not mark as readable.
- Each entry says the config's options that the report prints, under `config.options`.
- A preset refuses an entry whose options hold `config.options`.
