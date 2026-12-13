# Scan and act on plants

In the greenhouse, staff scan plant labels one after another, then act on all of them at once: move them to
another pot, mark or take them off sale, correct their name, or discard them. A single plant's page shows its
pot, batch, photos and history.

## Sub-features

- `scan-type` adds a plant by typing its barcode (damaged labels, handheld scanners).
- `scan-unknown` shows `Not found` for a barcode that doesn't exist.
- `scan-repot` moves the scanned plants to another pot size.
- `scan-discard` discards the scanned plants with an optional reason.
- `scan-rest-of-batch` adds the rest of the newest plant's batch.
- `plant-page` shows one plant with its actions and history.

## How to get to it (user POV)

- Scan (middle of the bottom bar), then the camera, or the `Barcode` field and `Add`.
- A barcode link on a batch page opens `/orgs/<orgId>/plants/<barcode>`.

## Driving it with verify

Preconditions:

- A batch exists: run the receive-batch steps first, or create one with
  `api('POST', \`/api/orgs/${orgId}/batches\`, …)`, and read barcodes from `api('GET', \`/api/orgs/${orgId}/plants?batchId=<id>\`)`.

- **Add by barcode.** On `${app}/orgs/${orgId}/scan`, `getByLabel('Barcode').fill('<barcode>')` then click `Add`.
  `Scanned (1)` lists it and a `With these 1 plant` card appears.
- **Unknown barcode.** Add `VN-XX-999999`. Its row shows `Not found`; it isn't counted in the actions card.
- **Repot.** `getByLabel('Move to pot size').selectOption({ label: '4 inch' })`, click `Move`. Notice `Moved 1.`
  Second view: the plant's API record shows the `4 inch` pot; `plant_events` gains a repot row.
- **Discard.** Choose the discard action, fill `Reason (optional), e.g. root rot`, confirm. Notice `Discarded N.`
  Second view: plant status is discarded; it still exists in the batch.
- **Plant page.** `page.goto(\`${app}/orgs/${orgId}/plants/<barcode>\`)`. Heading is the barcode; cards
  `Actions`, `Photos`, `History` show, and History lists the events above.
- **Proof.** Shots before and after each action; `snapshot` of the plant page history.

## Gotchas

- Camera scanning can't be verified headless; report it as not verified and use the `Barcode` field.
- Barcodes are typed with `autoCapitalize="characters"` on phones; the harness types exactly what you pass.
- The discard confirm button's text and the repot event's `type` value weren't checked when this recipe
  was written; read them from the page and `plant_events` on the first drive and fix this file.
- Repotting into a new sellable pot can create new product variants (shown under the notice).
