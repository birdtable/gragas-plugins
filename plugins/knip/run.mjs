// Runs knip with the built config, and a second time in production mode where the project asks for it. Green only
// where every run it started ended with 0.
import { spawnSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const PRODUCTION = false

// A word out of the command line is printed quoted, and never starts a line.
const q = (value) => JSON.stringify(String(value))
const say = (line) => process.stdout.write(`knip: ${line}\n`)
const red = (why) => {
	say(`error: ${why}`)
	process.exit(2)
}

const config = path.join(path.dirname(fileURLToPath(import.meta.url)), 'knip.json')

// The line names the config it runs with, so that it reads as what it does. No other word is taken.
const words = process.argv.slice(2)
if (words.length !== 2 || words[0] !== '--config' || path.resolve(words[1]) !== config) {
	red(`the words are --config and the knip.json beside this script, not ${q(words.join(' '))}`)
}

const installed = path.resolve('node_modules/knip')
let program
let version
try {
	const manifest = JSON.parse(readFileSync(path.join(installed, 'package.json'), 'utf8'))
	const { bin } = manifest
	version = manifest.version
	program = path.join(installed, typeof bin === 'string' ? bin : bin.knip)
} catch {
	red('knip is not installed in this folder')
}

const runs = [['the run', []]]
// knip has --no-suppressions from 6.55.0, and an older one ends its run on a flag it does not know.
const [major, minor] = String(version).split('.').map(Number)
const unsuppressed = major > 6 || (major === 6 && minor >= 55) ? ['--no-suppressions'] : []
if (PRODUCTION) runs.push(['the production run', ['--production', '--strict', ...unsuppressed]])

let failed = false
for (const [name, more] of runs) {
	say(name)
	const got = spawnSync(process.execPath, [program, '--config', config, ...more], { stdio: 'inherit' })
	if (got.status !== 0) {
		failed = true
		say(`error: ${name} ${got.error ? 'did not start' : got.signal ? `was ended by ${q(got.signal)}` : `ended with ${q(got.status)}`}`)
	}
}
process.exit(failed ? 1 : 0)
