# Plant Stock verification map

This directory is the maintained source for verifying what nursery staff can do in Plant Stock. Read this
index before driving the app, then use the matching feature file as the recipe.

## Baseline preconditions

- A run started with `V=.claude/skills/verify-plant-stock/bin/verify; ID=$($V up)`, built from the working
  tree you are verifying.
- `VERIFY_RUN=$ID $V doctor` prints `doctor: healthy`.
- Signed in (by the harness) as `Plant Stock Verify`, the Owner of `Verify Nursery` (`orgId` in drive scripts).
- Pot sizes `Tissue Culture Cup` (grow-on only, first) and `4 inch` (sellable). No batches until you add them.
- Shopify is off. Never drive an instance this run didn't start.

## Driving conventions

- Write a drive script (see `../drives/receive-batch.mjs`) and run `VERIFY_RUN=$ID $V browser <script> --label=<feature-id>`.
- Prefer roles and accessible names (`getByRole('button', { name: 'Receive 3 plants' })`), then labels and
  placeholders. Avoid CSS classes; they're Tailwind and change freely.
- Phone layout by default: the bottom bar shows Dashboard, Batches, Scan, Orders and More. Navigating by URL
  (`${app}/orgs/${orgId}/<page>`) is fine for setup; drive the nav itself when the change touches it.
- Use `api(...)` for setup state the feature doesn't cover, and for the second view of a mutation.
- Each run starts from the seeded state, but drives within a run share it. Use new names per drive or
  read IDs from the page rather than assuming `B-0001`.

## Proof and skip reporting

- Screenshot before and after the action, and an ARIA snapshot of the result.
- A mutation is proven by a second view: an `api` read of the stored value or a `sql` read of
  `plant_events` / `jobs`, not only the success notice.
- Record the feature ID and entry point with each artifact (`--label`).
- Report an entry point you couldn't drive (camera scanning, label printer, Shopify) as not verified, with
  the reason. Don't report it verified through a different path.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph describing the user-visible behavior, then
exactly four H2 sections in this order: `Sub-features`, `How to get to it (user POV)`,
`Driving it with verify`, `Gotchas`. Keep implementation details out; name user paths, stable handles,
required state, commands, and observable proof.

## Features

- [Receive a batch](./receive-batch.md): new tissue-culture batch → one barcoded plant per unit. **Proven
  end to end** by `drives/receive-batch.mjs` (2026-12-13).
- [Scan and act on plants](./scan-and-act.md): typed barcode entry, repot, discard, plant page and history.
- [Mark for sale and price](./mark-for-sale.md): batch → for sale, new SKUs on Products, setting a price.
- [Pot sizes](./pot-sizes.md): add, reorder, edit and delete the nursery's pot sizes.
- [Team invitations](./team-invitations.md): invite a member by email and role, pending list, revoke.

Recipes not marked proven were written from the code and haven't been driven yet. The first agent to drive
one fixes the recipe if it's wrong, adds its script to `../drives/`, and marks it proven here.
