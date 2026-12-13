---
name: verify-plant-stock
description: Drive a throwaway local Plant Stock instance (Go API + worker + built React app, signed in through the Clerk test instance) the way nursery staff do, in a phone-sized Chrome, and capture proof. Use to prove a frontend or backend change works in the real app, not only in tests, e.g. receiving a batch, scanning and repotting, marking for sale, pot sizes, team invitations.
---

# Verify Plant Stock

`bin/verify` starts an isolated copy of Plant Stock built from the working tree, signs a dedicated
test user in, and lets you drive it with Playwright scripts (in the Mac's Google Chrome) or plain
API calls. Each run has its own database, storage bucket and ports, so it never touches the
developer's own `make run` / `npm run dev` instance (:8080 / :5173) or another agent's run.

All paths below are relative to the repo root. `V=.claude/skills/verify-plant-stock/bin/verify`.
Shell state doesn't carry between commands, so put `VERIFY_RUN=<id>` in front of every call.

## What you're signed in as

- Clerk user `verify+clerk_test@example.com` ("Plant Stock Verify") in the **Clerk test instance**
  (`sk_test_…` in the repo `.env`). The harness creates it once if missing and refuses non-test keys.
- For the run, that user is a platform admin (`PLATFORM_ADMIN_EMAILS`) and the **Owner** of
  "Verify Nursery" (`ORG_ID`, usually 1), so it sees financials and every page.
- Seeded through the real API: the nursery, its accepted Owner invitation, and pot sizes
  `Tissue Culture Cup` (grow-on only) and `4 inch` (sellable). Shared plant names (Monstera
  deliciosa, …) come from migrations. Barcodes look like `VN-MD-000001`.
- **Shopify is off** for every run (empty `SHOPIFY_CLIENT_ID`). Never turn it on here: it would
  talk to a real store. Shopify sync can't be verified with this skill; say so in the PR.

## Launch

```sh
ID=$($V up)          # ~1-3 min: builds API, worker, web app; creates DB + bucket; seeds; prints the run id
```

Needs Docker Desktop running, Google Chrome installed, repo `.env` with `CLERK_SECRET_KEY=sk_test_…`,
and `frontend/.env.development.local` with `VITE_CLERK_PUBLISHABLE_KEY=pk_test_…`. It starts the
compose `postgres` and `storage` services if needed and installs `harness/node_modules` (playwright-core,
no browser download) on first use.

Ready means `up` printed `verify: ready. app http://localhost:<port>  nursery /orgs/<id>` and the id
on stdout: the API answered `/api/health`, migrations ran, and seeding through the API succeeded.
The build is a snapshot: after changing code, start a new run (`down` the old one).

## Doctor

```sh
VERIFY_RUN=$ID $V doctor
```

Read-only. Checks that the API/worker/web PIDs are the ones this run started and alive, the API and the
web proxy answer, the run's database exists, a minted session token is accepted and the user is a member
of the nursery, and Shopify is off. It prints which commit the run was built from. Run it first whenever
anything looks off; if it says FAIL, `down` and `up` again rather than patching the instance.

## Drive

**Browser** (the real user path). Write a drive script and run it:

```sh
VERIFY_RUN=$ID $V browser path/to/drive.mjs [--label=name] [--desktop] [--headed] [--video]
```

```js
// drive.mjs — default export gets everything it needs; no imports.
export default async ({ page, app, orgId, shot, snapshot, assert, api, sql }) => {
  await page.goto(`${app}/orgs/${orgId}/batches/new`)
  await page.getByRole('heading', { name: 'Receive a batch' }).waitFor()
  // …act with getByRole / getByLabel / getByPlaceholder, then:
  await shot('after-save')                       // full-page PNG
  await snapshot('after-save')                   // ARIA tree + URL
  const r = await api('GET', `/api/orgs/${orgId}/batches`)   // { status, body } as the same user
  assert(r.status === 200, 'batches listed')
  const rows = sql(`SELECT count(*) FROM plants`)            // [['3']]
}
```

- The harness signs in before your script runs (one-time Clerk sign-in token), at phone size
  390×844 (the app is phone-first: bottom nav, "More" for the rest). `--desktop` gives 1280×900 with
  top tabs. A thrown error fails the run and saves `NN-failure.png`.
- Use stable handles: headings (`PageHeader` titles are h1), button text, `aria-label`s (`Barcode`,
  `Move to pot size`, `New pot size`, `Role for <email>`), field labels (form fields are `<label>`
  wrappers, so `getByLabel('How many plants')` works; a field with a hint includes the hint text, so
  match with a substring or the placeholder).
- Wait on what the user sees (a heading, a notice, a URL), never a fixed sleep. Plant name search is
  debounced 250 ms and needs ≥2 characters.
- Working example: `drives/receive-batch.mjs`. Feature recipes: `features/README.md`.

**API only** (when the UI isn't the point, or to set up state fast):

```sh
VERIFY_RUN=$ID $V api GET /api/me
VERIFY_RUN=$ID $V api POST /api/orgs/1/pot-sizes '{"name":"6 inch","sellable":true}'
VERIFY_RUN=$ID $V sql "SELECT type, changed_by_name FROM plant_events"
VERIFY_RUN=$ID $V logs api        # also: worker, web
```

`api` mints a fresh Clerk session token per call (they last ~60 s). Prefer the browser for proof;
use `api`/`sql` for setup and for the second view of a mutation.

## Evidence

Evidence goes to `~/.cache/plant-stock-verify/evidence/<run id>/<label>/`: numbered screenshots,
`.aria.txt` snapshots, and `console.log` (browser console + page errors; Clerk's "development keys"
warning is expected). The `browser` command prints each path.

Proof standards:
- Drive the real user path in the browser: no test-only endpoints, no setting React state.
- Capture the action and the result (before and after shots), not only the final screen.
- Check side effects with a second view: `api` reads of what was stored, `sql` for history
  (`plant_events`, written by triggers, `changed_by_name = 'Plant Stock Verify'`) and `jobs` rows.
- Emails (invitations) go to Mailpit at http://localhost:8025 when it's running; `doctor` warns when it
  isn't, and then sending fails (the app reports a delivery error and still saves the invitation).
- Say plainly what wasn't verified: Shopify, camera scanning (use the typed `Barcode` field instead),
  Bluetooth label printing, real email delivery.

## Cleanup

```sh
VERIFY_RUN=$ID $V down     # kills only this run's PIDs, drops its database and bucket, deletes its run dir
$V list                    # runs left on this machine (running/stopped)
```

Evidence is kept. Always `down` after a failed `up` too (it prints the command). Never kill by process
name and never `down` a run you didn't start. The Clerk test user is shared and stays.

## Isolation and gotchas

- Shared: the compose Postgres (:5433) and SeaweedFS (:8333) containers, the Clerk test instance, and the
  Clerk user. Per run: database `nms_verify_<id>`, bucket `nms-verify-<id>`, random API and web ports.
- Several runs can go side by side. Drive scripts for one run must use that run's `VERIFY_RUN`.
- `up` builds the frontend with `vite build` (no type-check); run `npm run build` separately for that.
- The web app is served by `harness/serve.mjs`, which proxies `/api` like production's nginx.
- Clerk dev instances have rate limits; don't loop sign-ins.
- Not for GitHub Actions: it needs Docker Desktop, Chrome and the Clerk secret on the Mac.

## Helpers

- `bin/verify`: `up`, `doctor`, `api`, `browser`, `sql`, `logs`, `down`, `list` (run without arguments for usage).
- `harness/tool.mjs`: Clerk user/session/sign-in tokens, API calls, seeding, the browser runner.
- `harness/serve.mjs`: static server + `/api` proxy for the built web app.
- `drives/`: drive scripts that pass. Add one when you prove a new feature, and update `features/`.
