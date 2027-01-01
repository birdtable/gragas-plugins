// The publint rules of this project: {"rules":{"USE_FILES":"off","targets":"error"},"left_out":[]}
const RULES = {"USE_FILES":"off","targets":"error"}
const LEFT_OUT = []
import { execFileSync } from 'node:child_process'
import { existsSync, lstatSync, readFileSync, readdirSync } from 'node:fs'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { gunzipSync } from 'node:zlib'

const PUBLINT = '0.3.25'
const TARGETS = 'targets'
// The members of a package.json that name a file, and those that say what the package is. A pack whose copy differs in
// one of them was made from another package.json.
const NAMING = ['exports', 'imports', 'main', 'module', 'browser', 'types', 'typings', 'typesVersions', 'bin']
const AGED = ['name', 'version', 'type', 'files', ...NAMING]

// A name or a value out of a project or a pack is printed quoted, and never starts a line.
const q = (value) => JSON.stringify(String(value))
const say = (line) => process.stdout.write(`publint: ${line}\n`)

class Red extends Error {}
const red = (why) => {
	throw new Red(why)
}

const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v)
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b)

function json(bytes, what) {
	let out
	try {
		out = JSON.parse(bytes.toString('utf8').replace(/^\uFEFF/, ''))
	} catch {
		red(`${what} does not parse`)
	}
	if (!isObject(out)) red(`${what} is no object`)
	return out
}

// The members of a tar archive. It is red on whatever it cannot account for, since a reader that stops early judges
// less than an unpacker takes.
function untar(gz) {
	let data
	try {
		data = gunzipSync(gz)
	} catch {
		red('the pack does not unpack')
	}
	const files = new Map()
	const seen = new Set()
	const roots = new Set()
	const zero = (at) => data.subarray(at, at + 512).every((b) => b === 0)
	const text = (b) => {
		const end = b.indexOf(0)
		return b.subarray(0, end < 0 ? b.length : end).toString('utf8')
	}
	const octal = (b) => {
		const s = text(b).trim()
		if (!/^[0-7]+$/.test(s)) red('the pack has a header with a number that is not read')
		return parseInt(s, 8)
	}
	let long = null
	let at = 0
	for (;;) {
		if (at + 512 > data.length) red('the pack has no end marker')
		if (zero(at)) break
		const head = data.subarray(at, at + 512)
		let sum = 0
		for (let i = 0; i < 512; i++) sum += i >= 148 && i < 156 ? 32 : head[i]
		if (octal(head.subarray(148, 156)) !== sum) red('the pack has a header whose checksum is wrong')
		const type = String.fromCharCode(head[156])
		let size = octal(head.subarray(124, 136))
		if (long?.size !== undefined && !'xgLK'.includes(type)) size = long.size
		const body = data.subarray(at + 512, at + 512 + size)
		if (body.length !== size) red('the pack is cut short')
		at += 512 + Math.ceil(size / 512) * 512
		if (type === 'x' || type === 'g') {
			for (let i = 0; i < body.length; ) {
				const space = body.indexOf(32, i)
				const length = space < 0 ? NaN : Number(body.subarray(i, space).toString())
				if (!(length > 0) || i + length > body.length) red('the pack has an extended header that is not read')
				const record = body.subarray(space + 1, i + length - 1).toString('utf8')
				const eq = record.indexOf('=')
				const key = record.slice(0, eq)
				if (type === 'g' && (key === 'path' || key === 'size')) red('the pack names its members in a global header')
				if (type === 'x' && key === 'path') long = { ...long, name: record.slice(eq + 1) }
				if (type === 'x' && key === 'size') long = { ...long, size: Number(record.slice(eq + 1)) }
				i += length
			}
			continue
		}
		if (type === 'L') {
			long = { ...long, name: text(body) }
			continue
		}
		if (type === 'K') continue
		if (!['\0', '0', '1', '2', '5'].includes(type)) red(`the pack has an entry of the type ${q(type)}`)
		let name = long?.name
		long = null
		if (name === undefined) {
			name = text(head.subarray(0, 100))
			const prefix = head.subarray(257, 263).toString('latin1') === 'ustar\0' ? text(head.subarray(345, 500)) : ''
			if (prefix) name = `${prefix}/${name}`
		}
		const parts = name.replace(/\/+$/, '').split('/')
		if (parts.some((p) => p === '' || p === '.' || p === '..')) red(`the pack has a member named ${q(name)}`)
		const plain = parts.join('/')
		roots.add(parts[0])
		if (type === '5') continue
		if (seen.has(plain)) red(`the pack has ${q(plain)} twice`)
		seen.add(plain)
		// A link is no file: a target that is one is missing.
		if (type === '0' || type === '\0') {
			if (parts.length < 2) red(`the pack has ${q(plain)} outside a first folder`)
			files.set(parts.slice(1).join('/'), body)
		}
	}
	if (at + 1024 > data.length || !zero(at + 512)) red('the pack has no end marker')
	if (!data.subarray(at).every((b) => b === 0)) red('the pack has bytes after its end marker')
	if (roots.size !== 1) red('the pack has more than one first folder, or none')
	return { files, root: [...roots][0] }
}

// Every string a member names, with whether the member is exports or imports, where Node asks for "./".
function targets(pkg) {
	const out = []
	const walk = (member, value) => {
		if (typeof value === 'string') out.push({ member, value })
		else if (value && typeof value === 'object') for (const v of Object.values(value)) walk(member, v)
	}
	for (const member of NAMING) {
		if (member === 'browser') {
			// A string is a file. In a map a value from "./" is one; false and a bare name are not.
			const browser = pkg[member]
			if (typeof browser === 'string') out.push({ member, value: browser })
			else {
				for (const value of Object.values(browser ?? {})) {
					if (typeof value === 'string' && value.startsWith('./')) out.push({ member, value })
				}
			}
		} else if (member === 'typesVersions') {
			for (const map of Object.values(pkg[member] ?? {})) walk(member, map)
		} else walk(member, pkg[member])
	}
	// A bare name in imports is another package's.
	return out.filter((t) => t.member !== 'imports' || t.value.startsWith('./'))
}

// Whether a target is a file of the pack. Every branch of a condition and of a fallback list is asked for.
function found(files, { member, value }) {
	const want = path.posix.normalize(value).replace(/^\.\//, '')
	const names = [...files.keys()]
	if (want.includes('*')) {
		const parts = want.split('*').map((p) => p.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
		const form = new RegExp(`^${parts[0]}(.*)${parts.slice(1).join('(?:\\1)')}$`)
		return names.some((n) => form.test(n))
	}
	if (member === 'exports' && want.endsWith('/')) return names.some((n) => n.startsWith(want))
	if (files.has(want)) return true
	if (member !== 'main' && member !== 'browser') return false
	const dir = want.replace(/\/$/, '')
	const tried = ['.js', '.json', '.node'].flatMap((e) => [want + e, path.posix.join(dir, `index${e}`)])
	return tried.some((n) => files.has(n))
}

// What publint and the check of targets say of one package's files.
async function judge(publint, format, files, root) {
	const bytes = files.get('package.json')
	if (!bytes) red('the pack has no package.json')
	const pkg = json(bytes, "the pack's package.json")
	const out = []
	for (const member of NAMING) {
		const other = pkg.publishConfig?.[member]
		if (other !== undefined && !same(other, pkg[member])) {
			out.push({ key: TARGETS, code: TARGETS, level: 'error', message: `publishConfig has another ${member} than the pack's package.json: npm does not write it over` })
		}
	}
	for (const target of targets(pkg)) {
		if (!found(files, target)) {
			const how = ['types', 'typings', 'typesVersions'].includes(target.member) ? ' (name the file with its ending)' : ''
			out.push({ key: TARGETS, code: TARGETS, level: 'error', message: `${target.member} names ${q(target.value)}, which is no file of the pack${how}` })
		}
	}
	const given = [...files].map(([name, data]) => ({ name: `${root}/${name}`, data }))
	const { messages } = await publint({ pack: { files: given }, pkgDir: root, level: 'suggestion', strict: false })
	for (const m of messages) {
		// A code no entry names counts at publint's own level.
		out.push({ key: m.code, code: m.code, level: m.type === 'error' ? 'error' : 'warning', message: format(m, pkg) ?? m.code })
	}
	return out.flatMap((f) => {
		const level = RULES[f.key] ?? f.level
		return level === 'off' ? [] : [{ ...f, level }]
	})
}

async function load() {
	let entry
	try {
		entry = import.meta.resolve('publint')
	} catch {
		red('publint is not installed')
	}
	const version = json(readFileSync(new URL('../package.json', entry)), "publint's package.json").version
	if (version !== PUBLINT) red(`this run takes publint ${PUBLINT}, and ${q(version)} is installed`)
	const { publint } = await import(entry)
	const { formatMessage } = await import(new URL('./utils.js', entry))
	return { publint, format: (m, pkg) => formatMessage(m, pkg, { color: false }) }
}

// The one pack of a folder, or why there is none to judge.
function packOf(root, folder) {
	let at = root
	for (const part of ['.gragas', 'pack', ...folder.split('/').filter(Boolean)]) {
		at = path.join(at, part)
		if (!existsSync(at)) red('there is no pack: the build step makes it')
		if (!lstatSync(at).isDirectory()) red(`${q(path.relative(root, at))} is no folder`)
	}
	const packs = readdirSync(at).filter((n) => n.endsWith('.tgz'))
	if (packs.length !== 1) red(packs.length ? 'there is more than one pack' : 'there is no pack: the build step makes it')
	const file = path.join(at, packs[0])
	if (!lstatSync(file).isFile()) red('the pack is a link, or no file')
	return readFileSync(file)
}

// Every pack below .gragas/pack, by the folder of the package it is for.
function packFolders(root) {
	const out = []
	const walk = (dir, folder) => {
		for (const e of readdirSync(dir, { withFileTypes: true })) {
			if (e.isDirectory()) walk(path.join(dir, e.name), folder ? `${folder}/${e.name}` : e.name)
			else if (e.name.endsWith('.tgz') && !out.includes(folder)) out.push(folder)
		}
	}
	const top = path.join(root, '.gragas', 'pack')
	if (existsSync(top)) walk(top, '')
	return out
}

function aged(tree, packed) {
	for (const member of AGED) {
		const over = tree.publishConfig?.[member]
		if (!same(packed[member], tree[member]) && !(over !== undefined && same(packed[member], over))) {
			red(`the pack is not of this package.json: ${member} differs, so build it again`)
		}
	}
}

async function run() {
	const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..')
	let listed
	try {
		listed = execFileSync('git', ['-c', 'core.fsmonitor=false', 'ls-files', '-z'], { cwd: root, maxBuffer: 1 << 30 })
	} catch {
		red('git did not list the tracked files')
	}
	const tracked = listed.toString('utf8').split('\0').filter(Boolean)
	if (!tracked.length) red('git tracks no file')
	// A submodule is listed by its folder's own name, with none of its files.
	if (tracked.some((f) => f === '.gragas' || f === '.gragas/pack' || f.startsWith('.gragas/pack/'))) {
		red('git tracks .gragas/pack or a file below it: a committed pack would pass as built')
	}
	const { publint, format } = await load()
	let failed = false
	const fail = (line) => {
		failed = true
		say(line)
	}
	const packages = new Set()
	let judged = 0
	for (const file of tracked) {
		const parts = file.split('/')
		if (parts.at(-1) !== 'package.json' || parts.includes('node_modules')) continue
		const folder = parts.slice(0, -1).join('/')
		const named = q(folder || '.')
		packages.add(folder)
		if (LEFT_OUT.some((l) => folder === l || folder.startsWith(`${l}/`))) {
			say(`the package in ${named} is left out by a decision`)
			continue
		}
		try {
			const at = path.join(root, file)
			if (!existsSync(at)) red('its package.json is tracked and gone')
			const tree = json(readFileSync(at), 'its package.json')
			if (tree.private === true) {
				say(`the package in ${named} is not judged: it is private`)
				continue
			}
			if (!tree.name || !tree.version) {
				say(`the package in ${named} is not judged: with no name and version it cannot be published`)
				continue
			}
			const { files, root: first } = untar(packOf(root, folder))
			const bytes = files.get('package.json')
			if (!bytes) red('the pack has no package.json')
			aged(tree, json(bytes, "the pack's package.json"))
			judged++
			say(`the package in ${named} is judged`)
			for (const f of await judge(publint, format, files, first)) {
				const line = `${f.level} ${f.code} in ${named}: ${q(f.message)}`
				if (f.level === 'error') fail(line)
				else say(line)
			}
		} catch (e) {
			fail(`error in ${named}: ${e instanceof Red ? e.message : q(e?.message)}`)
		}
	}
	for (const folder of packFolders(root)) {
		if (!packages.has(folder)) fail(`error: the pack in ${q(path.posix.join('.gragas/pack', folder))} belongs to no package`)
	}
	say(`${judged} packages judged`)
	return failed ? 1 : 0
}

try {
	process.exitCode = await run()
} catch (e) {
	say(`error: ${e instanceof Red ? e.message : q(e?.message)}`)
	process.exitCode = 2
}
