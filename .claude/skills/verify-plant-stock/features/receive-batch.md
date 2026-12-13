# Receive a batch

Staff record a batch of plants that just arrived (usually tissue culture): pick the plant name, how many,
the starting pot, the date and the source. Plant Stock creates one plant per unit, each with its own
barcode, and opens the new batch with a prompt to print labels.

## Sub-features

- `receive-open` opens the form from the Batches page.
- `receive-pick-name` finds a plant name by typing part of it, or adds a new one under an existing name.
- `receive-save` creates the batch and N plants with barcodes, in the chosen (or smallest) pot.
- `receive-cost` (Owners only) records cost per plant; other roles don't see the field.
- `receive-no-pots` tells a nursery with no pot sizes to add them first.

## How to get to it (user POV)

- Batches (bottom bar) → `Receive a batch` button.
- URL `/orgs/<orgId>/batches/new`.

## Driving it with verify

Preconditions:

- Baseline state (pot sizes exist). `drives/receive-batch.mjs` is the passing script.

- **Open form.** `page.goto(\`${app}/orgs/${orgId}/batches/new\`)`. Heading `Receive a batch` appears.
- **Pick name.** `getByPlaceholder('Search plant names').fill('deliciosa')`, then
  `getByRole('button', { name: /Monstera deliciosa/ }).first().click()`. The field shows `Monstera deliciosa`
  with a `Change` button.
- **Enter details.** `getByLabel('How many plants').fill('3')`, `getByLabel('From (lab or seller)').fill('Verify Lab')`.
  The submit button reads `Receive 3 plants`.
- **Save.** Click `Receive 3 plants`. URL becomes `/orgs/<orgId>/batches/<id>?received=1`; heading
  `B-000N · Monstera deliciosa`; notice `Received 3 plants. Print their labels and stick one on each pot.`;
  section `Tissue Culture Cup (3)` lists barcodes like `VN-MD-000001`.
- **Second view.** `api('GET', \`/api/orgs/${orgId}/batches/${id}\`)` includes `Monstera deliciosa` and the source;
  `api('GET', \`/api/orgs/${orgId}/plants?batchId=${id}\`)` returns 3 plants.
- **History.** `sql(...)` on `plant_events` joined to `plants` for the batch: 3 rows of type `received`
  with `changed_by_name = 'Plant Stock Verify'`.
- **Proof.** `shot('form-filled')`, `shot('batch-received')`, `snapshot('batch-received')`.

## Gotchas

- The plant field's label includes its hint text; use the placeholder `Search plant names`.
- Results need ≥2 characters and a 250 ms debounce; wait for the result button, not a timer.
- `How many plants` is 1–500. The submit button stays disabled until a name is picked and a count entered.
- Batch codes and barcodes count up per nursery; a second drive in the same run gets `B-0002`.
- `Print labels` opens a print-only page; Bluetooth printing can't be verified here.
