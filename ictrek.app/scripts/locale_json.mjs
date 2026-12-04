#!/usr/bin/env node
/**
 * Export / import HybRAG (WeKnora) frontend i18n locale bundles as a single JSON file
 * for external translation & review, and write reviewed changes safely back into
 * `frontend/src/i18n/locales/<locale>/<domain>.ts`.
 *
 * Usage:
 *   node ictrek.app/scripts/locale_json.mjs export [--locale zh-TW] [--out path]
 *   node ictrek.app/scripts/locale_json.mjs import <json-file> [--locale zh-TW] [--base base.json] [--dry-run] [--force]
 */

import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { execSync } from 'node:child_process'

const __dirname = dirname(fileURLToPath(import.meta.url))
const REPO_ROOT = resolve(__dirname, '../..')
const LOCALES_DIR = join(REPO_ROOT, 'frontend/src/i18n/locales')
const DEFAULT_OUT_DIR = join(REPO_ROOT, 'ictrek.app/i18n')

const { LOCALE_DOMAINS, splitLocaleBundleByDomain } = await import(
  pathToFileURL(join(LOCALES_DIR, 'domains.ts')).href
)
const { writeLocaleModule } = await import(
  pathToFileURL(join(REPO_ROOT, 'frontend/src/i18n/localeSerialize.ts')).href
)

function printUsage() {
  console.log(`Usage:
  Export:
    node ictrek.app/scripts/locale_json.mjs export [--locale zh-TW] [--out <file.json>]

  Import (write back to 9 domain .ts files):
    node ictrek.app/scripts/locale_json.mjs import <reviewed.json> [--locale zh-TW] [--base <exported-base.json>] [--dry-run] [--force]

Options:
  --locale <code >   Locale directory under frontend/src/i18n/locales (default: zh-TW)
  --out <path>       Output JSON path for export (default: ictrek.app/i18n/HybRAG-<locale>.json)
  --base <path>      Optional original exported JSON for 3-way merge (only applies keys changed vs base)
  --dry-run          Validate and show change summary without modifying any .ts files
  --force            Write back even if placeholder mismatch warnings are detected
`)
}

function parseArgs(argv) {
  const [cmd, ...rest] = argv
  const opts = {
    cmd,
    positional: [],
    locale: 'zh-TW',
    out: null,
    base: null,
    dryRun: false,
    force: false,
  }
  for (let i = 0; i < rest.length; i++) {
    const arg = rest[i]
    if (arg === '--locale') {
      opts.locale = rest[++i]
    } else if (arg === '--out') {
      opts.out = rest[++i]
    } else if (arg === '--base') {
      opts.base = rest[++i]
    } else if (arg === '--dry-run') {
      opts.dryRun = true
    } else if (arg === '--force') {
      opts.force = true
    } else if (arg === '-h' || arg === '--help') {
      printUsage()
      process.exit(0)
    } else if (arg.startsWith('-')) {
      throw new Error(`Unknown option: ${arg}`)
    } else {
      opts.positional.push(arg)
    }
  }
  return opts
}

async function loadLocaleTree(locale) {
  const localeDir = join(LOCALES_DIR, locale)
  if (!existsSync(localeDir)) {
    throw new Error(`Locale directory not found: ${localeDir}`)
  }
  const merged = {}
  const cacheBust = Date.now()
  for (const domain of LOCALE_DOMAINS) {
    const domainPath = join(localeDir, `${domain}.ts`)
    if (!existsSync(domainPath)) continue
    const mod = await import(`${pathToFileURL(domainPath).href}?t=${cacheBust}`)
    Object.assign(merged, structuredClone(mod.default))
  }
  return merged
}

function flattenLeaves(obj, prefix = '', out = new Map()) {
  if (typeof obj === 'string') {
    out.set(prefix, obj)
    return out
  }
  if (Array.isArray(obj)) {
    // Preserve arrays as atomic leaves if any exist
    out.set(prefix, obj)
    return out
  }
  if (obj && typeof obj === 'object') {
    for (const [k, v] of Object.entries(obj)) {
      const next = prefix ? `${prefix}.${k}` : k
      flattenLeaves(v, next, out)
    }
  }
  return out
}

function setAtPath(tree, dottedPath, value) {
  const parts = dottedPath.split('.')
  let cur = tree
  for (let i = 0; i < parts.length - 1; i++) {
    const part = parts[i]
    if (!cur[part] || typeof cur[part] !== 'object' || Array.isArray(cur[part])) {
      cur[part] = {}
    }
    cur = cur[part]
  }
  cur[parts[parts.length - 1]] = value
}

function extractPlaceholders(str) {
  if (typeof str !== 'string') return []
  const matches = str.match(/\{[A-Za-z0-9_]+\}/g) ?? []
  return [...new Set(matches)].sort()
}

function sameArray(a, b) {
  return a.length === b.length && a.every((v, i) => v === b[i])
}

function gitShortHead() {
  try {
    return execSync('git rev-parse --short HEAD', {
      cwd: REPO_ROOT,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
    }).trim()
  } catch {
    return 'unknown'
  }
}

async function runExport(opts) {
  const tree = await loadLocaleTree(opts.locale)
  const leaves = flattenLeaves(tree)
  const outPath = opts.out
    ? resolve(process.cwd(), opts.out)
    : join(DEFAULT_OUT_DIR, `HybRAG-${opts.locale}.json`)

  mkdirSync(dirname(outPath), { recursive: true })
  const json = `${JSON.stringify(tree, null, 2)}\n`
  writeFileSync(outPath, json, 'utf8')

  const sizeKB = (Buffer.byteLength(json, 'utf8') / 1024).toFixed(1)
  console.log(`Exported ${opts.locale}:`)
  console.log(`  Output:  ${outPath}`)
  console.log(`  Keys:    ${leaves.size}`)
  console.log(`  Size:    ${sizeKB} KB`)
  console.log(`  Commit:  ${gitShortHead()}`)
}

async function runImport(opts) {
  const inputArg = opts.positional[0]
  if (!inputArg) {
    throw new Error('Missing input JSON file. Usage: import <reviewed.json> [--locale zh-TW]')
  }
  const inputPath = resolve(process.cwd(), inputArg)
  if (!existsSync(inputPath)) {
    throw new Error(`Input file not found: ${inputPath}`)
  }

  let incomingTree
  try {
    incomingTree = JSON.parse(readFileSync(inputPath, 'utf8'))
  } catch (err) {
    throw new Error(`Invalid JSON in ${inputPath}: ${err.message}`)
  }
  if (!incomingTree || typeof incomingTree !== 'object' || Array.isArray(incomingTree)) {
    throw new Error('Top-level JSON value must be an object')
  }

  let baseLeaves = null
  if (opts.base) {
    const basePath = resolve(process.cwd(), opts.base)
    if (!existsSync(basePath)) {
      throw new Error(`Base file not found: ${basePath}`)
    }
    baseLeaves = flattenLeaves(JSON.parse(readFileSync(basePath, 'utf8')))
  }

  const currentTree = await loadLocaleTree(opts.locale)
  const currentLeaves = flattenLeaves(currentTree)
  const incomingLeaves = flattenLeaves(incomingTree)

  const updatedKeys = []
  const missingInIncoming = []
  const extraInIncoming = []
  const typeMismatches = []
  const placeholderWarnings = []

  for (const key of incomingLeaves.keys()) {
    if (!currentLeaves.has(key)) {
      extraInIncoming.push(key)
    }
  }

  const mergedTree = structuredClone(currentTree)

  for (const [key, currentVal] of currentLeaves.entries()) {
    if (!incomingLeaves.has(key)) {
      missingInIncoming.push(key)
      continue
    }
    const incomingVal = incomingLeaves.get(key)

    // Type check (string vs array)
    if (typeof incomingVal !== typeof currentVal || Array.isArray(incomingVal) !== Array.isArray(currentVal)) {
      typeMismatches.push({ key, expected: Array.isArray(currentVal) ? 'array' : typeof currentVal, got: Array.isArray(incomingVal) ? 'array' : typeof incomingVal })
      continue
    }

    // 3-way merge when --base is provided: skip keys the translator did not touch
    if (baseLeaves && baseLeaves.has(key)) {
      const baseVal = baseLeaves.get(key)
      if (JSON.stringify(incomingVal) === JSON.stringify(baseVal)) {
        continue
      }
    }

    if (JSON.stringify(incomingVal) === JSON.stringify(currentVal)) {
      continue
    }

    if (typeof currentVal === 'string' && typeof incomingVal === 'string') {
      const expectedPh = extractPlaceholders(currentVal)
      const gotPh = extractPlaceholders(incomingVal)
      if (!sameArray(expectedPh, gotPh)) {
        placeholderWarnings.push({ key, expected: expectedPh, got: gotPh, before: currentVal, after: incomingVal })
      }
    }

    setAtPath(mergedTree, key, incomingVal)
    updatedKeys.push({ key, before: currentVal, after: incomingVal })
  }

  console.log(`Import summary (${opts.locale})${opts.dryRun ? ' [DRY RUN]' : ''}:`)
  console.log(`  Current keys:        ${currentLeaves.size}`)
  console.log(`  Updated keys:        ${updatedKeys.length}`)
  console.log(`  Missing in JSON:     ${missingInIncoming.length} (kept current values)`)
  console.log(`  Extra in JSON:       ${extraInIncoming.length} (ignored)`)
  console.log(`  Type mismatches:     ${typeMismatches.length}`)
  console.log(`  Placeholder issues:  ${placeholderWarnings.length}`)

  if (typeMismatches.length > 0) {
    console.error('\nType mismatches (first 10):')
    for (const m of typeMismatches.slice(0, 10)) {
      console.error(`  - ${m.key}: expected ${m.expected}, got ${m.got}`)
    }
    process.exitCode = 1
    return
  }

  if (placeholderWarnings.length > 0) {
    console.warn('\nPlaceholder mismatches (first 20):')
    for (const w of placeholderWarnings.slice(0, 20)) {
      console.warn(`  - ${w.key}: expected [${w.expected.join(', ')}], got [${w.got.join(', ')}]`)
      console.warn(`      before: ${w.before}`)
      console.warn(`      after:  ${w.after}`)
    }
    if (!opts.force && !opts.dryRun) {
      console.error('\nAborted due to placeholder mismatches. Fix them or re-run with --force.')
      process.exitCode = 1
      return
    }
  }

  if (updatedKeys.length > 0) {
    console.log('\nSample changes (first 10):')
    for (const item of updatedKeys.slice(0, 10)) {
      console.log(`  - ${item.key}`)
      console.log(`      - ${JSON.stringify(item.before)}`)
      console.log(`      + ${JSON.stringify(item.after)}`)
    }
  }

  if (opts.dryRun) {
    console.log('\nDry run complete; no files were modified.')
    return
  }

  const localeDir = join(LOCALES_DIR, opts.locale)
  const byDomain = splitLocaleBundleByDomain(mergedTree)
  for (const domain of LOCALE_DOMAINS) {
    writeLocaleModule(join(localeDir, `${domain}.ts`), byDomain[domain])
  }
  console.log(`\nWrote ${LOCALE_DOMAINS.length} domain files under ${localeDir}`)
}

const opts = parseArgs(process.argv.slice(2))
if (opts.cmd === 'export') {
  await runExport(opts)
} else if (opts.cmd === 'import') {
  await runImport(opts)
} else {
  printUsage()
  process.exit(1)
}
