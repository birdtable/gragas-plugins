# publint

The publint plugin checks the packed tarball of each npm package with [publint](https://publint.dev) 0.3.25: that
what the package publishes is what its `package.json` says. It is for the `config` target.

The project's build makes the tarball and the run reads it. The run packs nothing and starts no script of the
project.

## The pack

The build step puts one tarball of each package in `.gragas/pack/<folder>/`, where `<folder>` is the package's folder
(the root package's is `.gragas/pack/` itself):

```sh
rm -f .gragas/pack/*.tgz
mkdir -p .gragas/pack
npm pack --pack-destination .gragas/pack
```

Put `.gragas/pack/` in `.gitignore`: a tarball git tracks makes the run red.

## The run

`build` writes `.gragas/presets/publint/run.mjs`, and the run line is `node .gragas/presets/publint/run.mjs`. Install
publint at 0.3.25 in the project:

```sh
npm install --save-dev --save-exact publint@0.3.25
```

Every tracked `package.json` outside `node_modules` with a name and a version is judged, unless it says `private`. An
example or a fixture is a package too. The run prints each one it does not judge, with the reason.

The run is red where a package has no tarball, more than one, or one it cannot read whole; where the tarball's
`package.json` differs from the tree's in `name`, `version`, `type`, `files` or a member that names a file; and where
a tarball belongs to no package.

## Entries

An entry's key is a publint message code, as `FILE_DOES_NOT_EXIST`, or `targets`. Its level is `error`, `warning` or
off. A code no entry names counts at publint's own level.

`targets` is the run's own check: every file that `exports`, `imports`, `main`, `module`, `types`, `typings`,
`typesVersions`, `browser` and `bin` name is in the tarball (in a `browser` map, each value from `./`), every branch of a condition included. A `types` entry names its file
with the ending. It also says where `publishConfig` holds another value for one of these than the tarball's
`package.json`. An entry that turns `FILE_DOES_NOT_EXIST` off leaves `targets` on.

The run has one level for each key, for every package. Only an entry of the root package lowers one; one below the
root only raises it. A folder can be left out of the run only where every rule of the build leaves it out.

## No `gragas prove`

gragas starts only the programs a manifest grants, and the run is a script that `build` writes, so `gragas prove` has
no result for this plugin. The plugin's tests run the built script with publint 0.3.25 on tarballs made there, a good
one and bad ones.
