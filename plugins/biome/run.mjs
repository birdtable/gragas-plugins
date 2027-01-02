// Runs Biome with the built config and fails unless every file was linted. Biome alone exits 0 over a file it could
// not read.
import { execFileSync, spawnSync } from 'node:child_process'
import { statSync } from 'node:fs'
import { createRequire } from 'node:module'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const ENDINGS = ['js', 'jsx', 'mjs', 'cjs', 'ts', 'tsx', 'mts', 'cts', 'vue', 'svelte', 'astro']

// A name out of a project is printed quoted, and never starts a line.
const q = (value) => JSON.stringify(String(value))
const say = (line) => process.stdout.write(`biome: ${line}\n`)
const red = (why) => {
	say(`error: ${why}`)
	process.exit(2)
}

const built = path.dirname(fileURLToPath(import.meta.url))
const root = path.resolve(built, '../../..')

// The line names the config the run takes, so that it reads as what it does. No other word is taken.
const words = process.argv.slice(2)
if (words.length !== 2 || words[0] !== '--config-path' || path.resolve(root, words[1]) !== path.join(built, 'rules.json')) {
	red(`the words are --config-path and the rules.json beside this script, not ${q(words.join(' '))}`)
}

// The project's own lines, as build read them. What only a run can judge is judged here: their dates and their files.
const HELD = []
const isFile = (file) => {
	try {
		return statSync(path.join(root, file)).isFile()
	} catch {
		return false
	}
}
const today = new Date().toISOString().slice(0, 10)
for (const { path: file, exit, expires } of HELD) {
	if (expires < today) red(`the line for ${q(file)} expired on ${q(expires)}`)
	if (!isFile(file)) red(`a line names ${q(file)}, which is no file`)
	if (!exit.includes('#') && !isFile(exit)) red(`the line for ${q(file)} has the exit ${q(exit)}, which is no file`)
}

// The config's globs tell capitals apart, so a file.TS would be left out without a word.
let listed
try {
	listed = execFileSync('git', ['-c', 'core.fsmonitor=false', 'ls-files', '-z'], { cwd: root, maxBuffer: 1 << 30 })
} catch {
	red('git did not list the tracked files')
}
for (const file of listed.toString('utf8').split('\0')) {
	const ending = path.posix.extname(file).slice(1)
	if (ending !== ending.toLowerCase() && ENDINGS.includes(ending.toLowerCase())) {
		red(`${q(file)} is not linted: its ending has capital letters`)
	}
}

let program
try {
	program = createRequire(path.join(root, 'package.json')).resolve('@biomejs/biome/bin/biome')
} catch {
	red('@biomejs/biome is not installed')
}
const env = { ...process.env }
// This variable puts another program in Biome's place.
delete env.BIOME_BINARY
const got = spawnSync(
	process.execPath,
	[program, 'lint', `--config-path=${path.join(built, 'rules.json')}`, '--error-on-warnings', '--reporter=json', '.'],
	{ cwd: root, env, encoding: 'utf8', maxBuffer: 1 << 30 },
)

let report
try {
	report = JSON.parse(got.stdout)
} catch {
	process.stderr.write(got.stderr ?? '')
	red('Biome printed no report')
}
if (!Array.isArray(report?.diagnostics) || typeof report?.summary?.skipped !== 'number') {
	red('Biome printed a report this script does not read')
}
for (const diagnostic of report.diagnostics) say(q(JSON.stringify(diagnostic)))

const unread = report.diagnostics.filter((d) => String(d.category).includes('fs'))
if (report.summary.skipped !== 0 || unread.length > 0) red('Biome did not read every file')
if (got.status !== 0) {
	process.stderr.write(got.stderr ?? '')
	process.exit(got.status ?? 2)
}
say('every file was linted, with no finding that fails')
