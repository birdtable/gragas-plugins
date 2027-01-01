// supply.bumps.1: a dependency bump is its own change: one direct bump, and nothing but what belongs to it.
// A test copy. Danger supplies `danger`, `fail` and `schedule`: so this file loads no module.
const ID = "supply.bumps.1"
const PARTS = ["dependencies", "devDependencies", "optionalDependencies", "peerDependencies"]
const LOCKS = ["go.sum", "package-lock.json", "pnpm-lock.yaml", "pnpm-workspace.yaml", "yarn.lock", "bun.lock", "bun.lockb"]
const INDIRECT = /^\/\/[^\S\ufeff]*indirect(;[^\S\ufeff]+\S[^]*)?$/
const isManifest = (path) => /(^|\/)(package\.json|go\.mod)$/.test(path)

// The modules go.mod names itself, and those it puts in the place of another.
function goModules(text) {
  const out = []
  let block = ""
  for (const line of text.split("\n").map((l) => l.replace(/^[ \t\r]+|[ \t\r]+$/g, ""))) {
    const code = line.replace(/\s*\/\/[^]*$/, "")
    const opens = /^(require|replace|exclude|retract)\s*\($/.exec(code)
    if (code === ")") block = ""
    else if (opens) block = opens[1]
    else {
      const words = code.split(/\s+/).map((word) => word.replace(/^["`]|["`]$/g, ""))
      const directive = block || words.shift()
      if (directive === "require" && /^v\S/.test(words[1] ?? "")) {
        if (!INDIRECT.test(/\/\/[^]*$/.exec(line)?.[0] ?? "")) out.push(words[0])
      } else if (directive === "replace" && words.includes("=>")) {
        const [module, version] = words.slice(words.indexOf("=>") + 1)
        if (/^v\S/.test(version ?? "")) out.push(module)
      }
    }
  }
  return [...new Set(out)]
}

// The versions a manifest gives each dependency it names itself, one set for each name.
function versions(path, text) {
  let pairs
  if (path.endsWith("go.mod")) {
    pairs = goModules(text).flatMap((name) => {
      const literal = name.replace(/[.+?^${}()|[\]\\*]/g, "\\$&")
      return [...text.matchAll(new RegExp(`(?:^|\\s)${literal}\\s+(v\\S+)`, "gm"))].map((m) => [name, m[1]])
    })
  } else {
    const manifest = JSON.parse(text)
    pairs = PARTS.flatMap((part) => Object.entries(manifest?.[part] ?? {})).filter(([, range]) => !/^(workspace|file|link):/.test(String(range)))
  }
  const all = new Map()
  for (const [name, version] of pairs) all.set(name, (all.get(name) ?? new Set()).add(version))
  return all
}

const same = (a, b) => a.size === b.size && [...a].every((v) => b.has(v))

schedule(async () => {
  const { modified_files: modified, created_files: created, deleted_files: deleted } = danger.git
  // Danger starts this only over a diff with text. No file in it then means it could not read that text, as with an
  // external diff program: no run, never no bump.
  if (!modified.length && !created.length && !deleted.length) throw new Error("Danger read no changed file from git's diff")
  const moved = new Set()
  const manifests = modified.filter(isManifest).sort()
  for (const path of manifests) {
    const text = await danger.git.diffForFile(path)
    // Danger reads a file it could not read as "": that is no run, never no bump.
    if (!text || !text.before || !text.after) throw new Error(`${path} was read as empty before or after the change`)
    const [now, was] = [versions(path, text.after), versions(path, text.before)]
    for (const name of now.keys()) if (was.has(name) && !same(now.get(name), was.get(name))) moved.add(name)
  }
  const bumped = [...moved].sort()
  if (!bumped.length) return
  if (bumped.length > 1) fail(`${ID}: ${bumped.length} direct dependencies are bumped in one change (${bumped.join(", ")}): bump one in each change`, manifests[0], 1)
  const beside = [...new Set([...modified, ...created, ...deleted])].sort()
  for (const path of beside) {
    if (isManifest(path) || LOCKS.includes(path.split("/").at(-1)) || /(^|\/)vendor\//.test(path)) continue
    fail(`${ID}: ${path} changes beside the bump of ${bumped.join(", ")}: a bump is its own change`, path, 1)
  }
})
