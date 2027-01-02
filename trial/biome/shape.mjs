// A trial: what Biome 2.6.12 does with one built config on made-up projects. It prints, for each case, the exit code,
// the counts of the JSON report and each diagnostic's category, severity and file.
import { spawnSync } from 'node:child_process'
import { chmodSync, mkdirSync, mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const BIOME = path.join(path.dirname(fileURLToPath(import.meta.url)), 'node_modules/.bin/biome')
const RULE = 'noExcessiveCognitiveComplexity'
const CONFIGS = ['biome.json', 'biome.jsonc', '.biome.json', '.biome.jsonc']
const ENDINGS = '**/*.{js,jsx,mjs,cjs,ts,tsx,mts,cts}'

const bad = 'export function f(a: number, b: number) {\n  if (a) { if (b) { return 1 } }\n  return 0\n}\n'
const good = 'export const g = 1\n'
const off = '{"root":false,"linter":{"rules":{"complexity":{"noExcessiveCognitiveComplexity":"off"}}}}'

const rule = (level, max) => ({ level, options: { maxAllowedComplexity: max } })
function config({ level = 'error', max = 1, includes, overrides, maxSize } = {}) {
  return JSON.stringify({
    formatter: { enabled: false },
    assist: { enabled: false },
    files: { includes: includes ?? [ENDINGS, ...CONFIGS.map((n) => `!!**/${n}`)], ...(maxSize ? { maxSize } : {}) },
    linter: { rules: { preset: 'none', complexity: { [RULE]: rule(level, max) } } },
    ...(overrides ? { overrides } : {}),
  })
}

function run(name, files, { built = config(), env = {}, unreadable = [], from = '', whole = false } = {}) {
  const dir = mkdtempSync(path.join(tmpdir(), 'shape-'))
  const write = (file, data) => {
    mkdirSync(path.dirname(path.join(dir, file)), { recursive: true })
    writeFileSync(path.join(dir, file), data)
  }
  write('.gragas/presets/biome/rules.json', built)
  for (const [file, data] of Object.entries(files)) write(file, data)
  for (const file of unreadable) chmodSync(path.join(dir, file), 0)
  const got = spawnSync(
    BIOME,
    ['lint', `--config-path=${path.join(dir, '.gragas/presets/biome/rules.json')}`, '--error-on-warnings', '--reporter=json', '.'],
    { cwd: path.join(dir, from), env: { ...process.env, ...env }, encoding: 'utf8' },
  )
  let said = '(no JSON report)'
  try {
    const report = JSON.parse(got.stdout)
    said = JSON.stringify({
      summary: report.summary,
      diagnostics: report.diagnostics.map((d) => ({ category: d.category, severity: d.severity, location: d.location })),
    })
  } catch {
    said += ` ${JSON.stringify(got.stdout.slice(0, 300))}`
  }
  console.log(`== ${name}: exit ${got.status}\n${said}`)
  if (whole) console.log(`stdout ${JSON.stringify(got.stdout)}\nstderr ${JSON.stringify(got.stderr.slice(0, 600))}`)
  if (said.startsWith('(no')) console.log(JSON.stringify(got.stderr.slice(0, 600)))
}

const a = { 'src/a.ts': bad }
run('base', a, { whole: true })
run('good', { 'src/a.ts': good })
run('bytes that are not UTF-8', { 'src/a.ts': Buffer.concat([Buffer.from('// \xff\xfe\n', 'latin1'), Buffer.from(bad)]), 'src/b.ts': good })
run('UTF-16', { 'src/a.ts': Buffer.from(`\ufeff${bad}`, 'utf16le'), 'src/b.ts': good })
run('unreadable', { ...a, 'src/b.ts': good }, { unreadable: ['src/a.ts'] })
run('parse error', { 'src/a.ts': 'export const = (\n' }, { whole: true })
run('no code file', { 'README.md': '# a\n' })
run('over maxSize beside a good file', { ...a, 'src/b.ts': good }, { built: config({ maxSize: 40 }) })
for (const word of ['biome-ignore', 'biome-ignore-all', 'biome-ignore-start']) {
  run(word, { 'src/a.ts': `// ${word} lint: made up\n${bad}` })
}
run('unused biome-ignore', { 'src/a.ts': `// biome-ignore lint: made up\n${good}` })
for (const name of CONFIGS) {
  run(`nested ${name}, shut off`, { ...a, [`src/${name}`]: off })
}
run('nested broken JSON, shut off', { ...a, 'src/biome.json': '{' })
run('nested, one !', { ...a, 'src/biome.json': off }, { built: config({ includes: [ENDINGS, '!**/biome.json'] }) })
run('only config below the root, bad', { 'web/biome.json': '{"linter":{"enabled":false}}', 'web/src/a.ts': bad })
run('only config below the root, good', { 'web/biome.json': '{}', 'web/src/a.ts': good })
// A run from the folder that holds its own config, with the built config named from outside it.
const web = (code) => ({ 'web/biome.json': '{"linter":{"enabled":false}}', 'web/src/a.ts': code })
run('from the folder with its own config, bad', web(bad), { from: 'web' })
run('from the folder with its own config, good', web(good), { from: 'web' })
run('root config turns the linter off', { ...a, 'biome.json': '{"linter":{"enabled":false}}' })
run('capitals', { 'src/a.TS': bad })
run('capitals named', { 'src/a.TS': bad }, { built: config({ includes: [ENDINGS, '**/*.TS'] }) })
run('info level', a, { built: config({ level: 'info' }) })
run('BIOME_BINARY', a, { env: { BIOME_BINARY: '/usr/bin/true' } })
const two = { 'x/a.ts': bad, 'y/a.ts': bad }
run('override off in x', two, { built: config({ overrides: [{ includes: ['x/**'], linter: { rules: { complexity: { [RULE]: 'off' } } } }] }) })
run('override number in x', two, { built: config({ overrides: [{ includes: ['x/**'], linter: { rules: { complexity: { [RULE]: rule('error', 200) } } } }] }) })
run('override info in x', two, { built: config({ overrides: [{ includes: ['x/**'], linter: { rules: { complexity: { [RULE]: rule('info', 1) } } } }] }) })
// A config with no rule at the top: each rule is switched on in an override alone, and exempt files are taken out of it.
const noRules = (overrides, maxSize) =>
  JSON.stringify({
    formatter: { enabled: false },
    assist: { enabled: false },
    files: { includes: [ENDINGS], ...(maxSize ? { maxSize } : {}) },
    linter: { rules: { preset: 'none' } },
    overrides,
  })
const on = (includes, level = 'error') => ({ includes, linter: { rules: { complexity: { [RULE]: rule(level, 1) } } } })
const three = { 'x/a.ts': bad, 'x/a.test.ts': bad, 'y/a.ts': bad }
run('on in an override alone, all files', three, { built: noRules([on(['**'])]), whole: true })
run('on in an override alone, tests exempt', three, { built: noRules([on(['**', '!**/*.test.ts'])]) })
run('on in an override alone, one folder', three, { built: noRules([on(['x/**'])]) })
run('a large maxSize', a, { built: noRules([on(['**'])], 1073741824) })
run('unknown rule name', a, { built: JSON.stringify({ linter: { rules: { preset: 'none', complexity: { noSuchRule: 'error' } } } }), whole: true })
const script = '<script lang="ts">\n' + bad + '</script>\n'
for (const ending of ['vue', 'svelte', 'astro']) {
  const body = ending === 'astro' ? `---\n${bad}---\n` : script
  run(ending, { [`src/a.${ending}`]: body }, { built: config({ includes: [`**/*.${ending}`] }) })
}
