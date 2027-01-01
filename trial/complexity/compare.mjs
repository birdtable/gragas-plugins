// Counts each made-up function with Biome's noExcessiveCognitiveComplexity and with eslint-plugin-sonarjs 2.0.4, at a
// limit of 1 (to read the counts), 15 and 20. Red where the lock holds another sonarjs, where a tool could not read a
// file, or where a tool reported nothing at all.
import { spawnSync } from 'node:child_process'
import { appendFileSync, cpSync, mkdtempSync, readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import os from 'node:os'
import path from 'node:path'

const here = import.meta.dirname
const red = (why) => {
	console.log(`::error::${why}`)
	process.exit(1)
}
const lock = JSON.parse(readFileSync(path.join(here, 'sonar/package-lock.json'), 'utf8'))
const held = Object.entries(lock.packages).filter(([k]) => k.endsWith('node_modules/eslint-plugin-sonarjs')).map(([, v]) => v.version)
if (held.join() !== '2.0.4') red(`the lock holds eslint-plugin-sonarjs ${held}`)

const cases = readdirSync(path.join(here, 'cases')).sort()
const work = mkdtempSync(path.join(os.tmpdir(), 'cases-'))
cpSync(path.join(here, 'cases'), work, { recursive: true })

function biome(limit) {
	const config = mkdtempSync(path.join(os.tmpdir(), 'config-'))
	writeFileSync(path.join(config, 'biome.json'), readFileSync(path.join(here, 'biome.json.in'), 'utf8').replace('LIMIT', limit))
	const run = spawnSync(path.join(here, 'biome/node_modules/.bin/biome'), ['lint', `--config-path=${config}`, '--reporter=github', '--max-diagnostics=none', ...cases], { cwd: work, encoding: 'utf8' })
	if (run.status !== 0 && run.status !== 1) red(`Biome ended ${run.status}: ${run.stderr}`)
	const found = new Map(cases.map((name) => [name, new Map()]))
	for (const line of run.stdout.split('\n')) {
		const m = line.match(/^::error title=lint\/complexity\/noExcessiveCognitiveComplexity,file=([^,]+),line=(\d+),.*::Excessive complexity of (\d+) detected/)
		if (m) found.get(path.basename(m[1])).set(Number(m[2]), Number(m[3]))
		else if (line.startsWith('::')) red(`Biome said something else: ${line.slice(2)}`)
	}
	return found
}

async function sonar(limit) {
	const require = createRequire(path.join(here, 'sonar/package.json'))
	const { ESLint } = require('eslint')
	const eslint = new ESLint({
		cwd: work,
		overrideConfigFile: true,
		overrideConfig: [{
			files: ['**/*.ts', '**/*.tsx'],
			languageOptions: { parser: require('@typescript-eslint/parser'), parserOptions: { ecmaFeatures: { jsx: true } } },
			plugins: { sonarjs: require('eslint-plugin-sonarjs') },
			rules: { 'sonarjs/cognitive-complexity': ['error', limit] },
		}],
	})
	const found = new Map(cases.map((name) => [name, new Map()]))
	for (const result of await eslint.lintFiles(cases)) {
		for (const m of result.messages) {
			const count = m.message.match(/Cognitive Complexity from (\d+) to/)
			if (m.fatal || !count) red(`ESLint said something else of ${result.filePath}: ${m.message}`)
			found.get(path.basename(result.filePath)).set(m.line, Number(count[1]))
		}
	}
	return found
}

const counts = [biome(1), await sonar(1)]
const over = [[biome(15), await sonar(15)], [biome(20), await sonar(20)]]
for (const [i, found] of counts.entries()) {
	if (![...found.values()].some((lines) => lines.size)) red(`${['Biome', 'sonarjs'][i]} reported nothing`)
}
const rows = ['| function (file:line) | Biome | sonarjs 2.0.4 | higher | over 15 (B / s) | over 20 (B / s) |', '|---|---|---|---|---|---|']
for (const name of cases) {
	const lines = [...new Set(counts.flatMap((found) => [...found.get(name).keys()]))].sort((a, b) => a - b)
	for (const line of lines.length ? lines : [0]) {
		const [b, s] = counts.map((found) => found.get(name).get(line))
		const higher = (b ?? 1) === (s ?? 1) ? 'same' : (b ?? 1) > (s ?? 1) ? 'Biome' : 'sonarjs'
		const marks = over.map((pair) => pair.map((found) => (found.get(name).has(line) ? 'yes' : 'no')).join(' / '))
		rows.push(`| ${name}:${line} | ${b ?? '<=1'} | ${s ?? '<=1'} | ${higher} | ${marks[0]} | ${marks[1]} |`)
	}
}
const table = rows.join('\n')
console.log(table)
if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, `${table}\n`)
