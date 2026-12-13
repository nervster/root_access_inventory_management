// The Node half of `verify`: Clerk sign-in, API calls, seeding, and browser drives.
// Run through bin/verify, which sets REPO, RUN_DIR and EVIDENCE_DIR.
import { execFileSync } from 'node:child_process'
import { mkdirSync, readFileSync, writeFileSync, existsSync } from 'node:fs'
import path from 'node:path'
import { pathToFileURL } from 'node:url'

const REPO = process.env.REPO
const RUN_DIR = process.env.RUN_DIR
const EVIDENCE_DIR = process.env.EVIDENCE_DIR

export const VERIFY_EMAIL = 'verify+clerk_test@example.com'

function readEnvFile(file) {
  const values = {}
  if (!existsSync(file)) return values
  for (const line of readFileSync(file, 'utf8').split('\n')) {
    const match = line.match(/^\s*([A-Z0-9_]+)\s*=\s*(.*)\s*$/)
    if (match) values[match[1]] = match[2].replace(/^["']|["']$/g, '')
  }
  return values
}

const run = RUN_DIR ? readEnvFile(path.join(RUN_DIR, 'run.env')) : {}

function setRunValue(key, value) {
  run[key] = String(value)
  writeFileSync(path.join(RUN_DIR, 'run.env'), Object.entries(run).map(([k, v]) => `${k}=${v}`).join('\n') + '\n')
}

function clerkSecret() {
  const key = process.env.CLERK_SECRET_KEY || readEnvFile(path.join(REPO, '.env')).CLERK_SECRET_KEY
  if (!key) throw new Error('CLERK_SECRET_KEY is missing from the repo .env')
  // Sign-in tokens and minted sessions are for the test instance only; never point this at production.
  if (!key.startsWith('sk_test_')) throw new Error('CLERK_SECRET_KEY is not a test-instance key (sk_test_…); refusing to drive it')
  return key
}

async function clerk(method, urlPath, body) {
  const res = await fetch(`https://api.clerk.com/v1${urlPath}`, {
    method,
    headers: { authorization: `Bearer ${clerkSecret()}`, 'content-type': 'application/json' },
    body: body ? JSON.stringify(body) : undefined,
  })
  const text = await res.text()
  if (!res.ok) throw new Error(`Clerk ${method} ${urlPath}: ${res.status} ${text}`)
  return text ? JSON.parse(text) : null
}

// The verify user lives in the Clerk test instance; it's made once and reused by every run.
async function ensureUser() {
  const found = await clerk('GET', `/users?email_address=${encodeURIComponent(VERIFY_EMAIL)}`)
  if (found.length > 0) return found[0].id
  const user = await clerk('POST', '/users', {
    email_address: [VERIFY_EMAIL],
    first_name: 'Plant Stock',
    last_name: 'Verify',
    skip_password_requirement: true,
  })
  return user.id
}

// Session tokens last about a minute, so mint a fresh one for every API call.
async function sessionToken() {
  if (!run.CLERK_SESSION_ID) {
    const userId = run.CLERK_USER_ID || (await ensureUser())
    const session = await clerk('POST', '/sessions', { user_id: userId })
    setRunValue('CLERK_USER_ID', userId)
    setRunValue('CLERK_SESSION_ID', session.id)
  }
  try {
    return (await clerk('POST', `/sessions/${run.CLERK_SESSION_ID}/tokens`, {})).jwt
  } catch (err) {
    // The session may have expired between calls; start a new one once.
    const session = await clerk('POST', '/sessions', { user_id: run.CLERK_USER_ID })
    setRunValue('CLERK_SESSION_ID', session.id)
    return (await clerk('POST', `/sessions/${session.id}/tokens`, {})).jwt
  }
}

async function api(method, urlPath, body) {
  const res = await fetch(`http://localhost:${run.API_PORT}${urlPath}`, {
    method,
    headers: { authorization: `Bearer ${await sessionToken()}`, 'content-type': 'application/json' },
    body: body === undefined ? undefined : typeof body === 'string' ? body : JSON.stringify(body),
  })
  const text = await res.text()
  let json
  try {
    json = text ? JSON.parse(text) : null
  } catch {
    json = text
  }
  return { status: res.status, body: json }
}

// Reads the run's database for side effects the UI doesn't show (e.g. plant_events history).
// Returns rows as arrays of strings. Runs as the nms superuser, so Row-Level Security doesn't apply.
function sql(query) {
  const out = execFileSync(
    'docker',
    ['compose', '--project-directory', REPO, '-f', path.join(REPO, 'docker-compose.yml'), 'exec', '-T', 'postgres',
      'psql', '-U', 'nms', '-d', run.DB_NAME, '-tA', '-F', '\t', '-c', query],
    { encoding: 'utf8' },
  )
  return out.split('\n').filter(Boolean).map((line) => line.split('\t'))
}

function must(result, what) {
  if (result.status >= 300) throw new Error(`${what}: HTTP ${result.status} ${JSON.stringify(result.body)}`)
  return result.body
}

// A usable nursery through the real API: the verify user is a platform admin for this run (bin/verify
// sets PLATFORM_ADMIN_EMAILS), creates the nursery with itself as Owner, accepts, and adds pot sizes.
async function seed() {
  if (run.ORG_ID) return run.ORG_ID
  const created = must(
    await api('POST', '/api/platform/organizations', { name: 'Verify Nursery', ownerEmail: VERIFY_EMAIL }),
    'create nursery',
  )
  must(await api('POST', `/api/me/invitations/${created.ownerInvitation.id}/accept`), 'accept Owner invitation')
  const orgId = created.organization.id
  must(await api('POST', `/api/orgs/${orgId}/pot-sizes`, { name: 'Tissue Culture Cup', sellable: false }), 'add pot size')
  must(await api('POST', `/api/orgs/${orgId}/pot-sizes`, { name: '4 inch', diameterInches: 4, sellable: true }), 'add pot size')
  setRunValue('ORG_ID', orgId)
  return orgId
}

// Opens the app in the Mac's Chrome, signs the verify user in with a one-time Clerk sign-in token,
// then runs the drive script: `export default async ({ page, app, orgId, shot, snapshot, assert, api, sql }) => {}`.
async function browser(scriptPath, flags) {
  const { chromium } = await import('playwright-core')
  const label = flags.label || path.basename(scriptPath, path.extname(scriptPath))
  const outDir = path.join(EVIDENCE_DIR, label)
  mkdirSync(outDir, { recursive: true })
  const app = `http://localhost:${run.WEB_PORT}`
  const viewport = flags.desktop ? { width: 1280, height: 900 } : { width: 390, height: 844 } // phone-first
  const browserInstance = await chromium.launch({ channel: 'chrome', headless: !flags.headed })
  const context = await browserInstance.newContext({ viewport, recordVideo: flags.video ? { dir: outDir } : undefined })
  const page = await context.newPage()
  const consoleLog = []
  page.on('console', (m) => consoleLog.push(`[${m.type()}] ${m.text()}`))
  page.on('pageerror', (e) => consoleLog.push(`[pageerror] ${e.message}`))

  let step = 0
  const shot = async (name) => {
    const file = path.join(outDir, `${String(++step).padStart(2, '0')}-${name}.png`)
    await page.screenshot({ path: file, fullPage: true })
    console.log(`evidence: ${file}`)
    return file
  }
  const snapshot = async (name) => {
    const file = path.join(outDir, `${String(++step).padStart(2, '0')}-${name}.aria.txt`)
    writeFileSync(file, `${page.url()}\n\n${await page.locator('body').ariaSnapshot()}\n`)
    console.log(`evidence: ${file}`)
    return file
  }
  const assert = (condition, message) => {
    if (!condition) throw new Error(`assertion failed: ${message}`)
    console.log(`ok: ${message}`)
  }

  let failed
  try {
    const ticket = await clerk('POST', '/sign_in_tokens', { user_id: run.CLERK_USER_ID || (await ensureUser()), expires_in_seconds: 300 })
    await page.goto(`${app}/sign-in`)
    await page.waitForFunction(() => window.Clerk?.loaded, null, { timeout: 30_000 })
    await page.evaluate(async (token) => {
      const signIn = await window.Clerk.client.signIn.create({ strategy: 'ticket', ticket: token })
      await window.Clerk.setActive({ session: signIn.createdSessionId })
    }, ticket.token)
    await page.goto(app)
    await page.getByRole('link', { name: 'Plant Stock' }).first().waitFor({ timeout: 30_000 })
    console.log('signed in as', VERIFY_EMAIL)

    const drive = (await import(pathToFileURL(path.resolve(scriptPath)).href)).default
    await drive({ page, app, orgId: Number(run.ORG_ID), shot, snapshot, assert, api, sql })
  } catch (err) {
    failed = err
    await shot('failure').catch(() => {})
  } finally {
    writeFileSync(path.join(outDir, 'console.log'), consoleLog.join('\n') + '\n')
    await context.close()
    await browserInstance.close()
  }
  console.log(`evidence dir: ${outDir}`)
  if (failed) throw failed
}

const [command, ...args] = process.argv.slice(2)
const flags = Object.fromEntries(args.filter((a) => a.startsWith('--')).map((a) => {
  const [k, v] = a.slice(2).split('=')
  return [k, v ?? true]
}))
const positional = args.filter((a) => !a.startsWith('--'))

try {
  switch (command) {
    case 'ensure-user':
      console.log(await ensureUser())
      break
    case 'token':
      console.log(await sessionToken())
      break
    case 'api': {
      const [method, urlPath, body] = positional
      const result = await api(method.toUpperCase(), urlPath, body)
      console.log(JSON.stringify(result, null, 2))
      if (result.status >= 400) process.exitCode = 1
      break
    }
    case 'seed':
      console.log(`ORG_ID=${await seed()}`)
      break
    case 'browser':
      await browser(positional[0], flags)
      break
    default:
      console.error(`unknown command ${command}`)
      process.exitCode = 2
  }
} catch (err) {
  console.error(err.message)
  process.exitCode = 1
}
