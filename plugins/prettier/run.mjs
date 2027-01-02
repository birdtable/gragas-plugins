// Runs Prettier's check with the built config. gragas's own files are left out: the project's options say how its code
// is written, not how gragas writes.
import { spawnSync } from 'node:child_process'
import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

// A name out of a project is printed quoted, and never starts a line.
const red = (why) => {
	process.stdout.write(`prettier: error: ${why}\n`)
	process.exit(2)
}

const built = path.dirname(fileURLToPath(import.meta.url))
const root = path.resolve(built, '../../..')
const config = path.join(built, 'prettier.json')

// The line names the config the run takes, so that it reads as what it does. No other word is taken.
const words = process.argv.slice(2)
if (words.length !== 2 || words[0] !== '--config' || path.resolve(root, words[1]) !== config) {
	red(`the words are --config and the prettier.json beside this script, not ${JSON.stringify(words.join(' '))}`)
}

let program
try {
	program = createRequire(path.join(root, 'package.json')).resolve('prettier/bin/prettier.cjs')
} catch {
	red('prettier is not installed')
}
const env = { ...process.env }
// With a number here, Prettier stops after its first file and ends 0 whatever the others hold.
delete env.PRETTIER_PERF_REPEAT
// This variable puts another program in Prettier's place.
delete env.PRETTIER_EXPERIMENTAL_CLI
const got = spawnSync(
	process.execPath,
	[program, '--check', '--config', config, '--ignore-path', path.join(root, '.gitignore'), '.', '!.gragas'],
	{ cwd: root, env, stdio: 'inherit' },
)
if (got.status === null) {
	red(`Prettier did not end by itself: ${JSON.stringify(String(got.error?.code ?? got.signal))}`)
}
process.exit(got.status)
