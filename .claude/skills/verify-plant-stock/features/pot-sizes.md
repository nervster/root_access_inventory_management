# Pot sizes

Each nursery keeps its own pot sizes, smallest first; plants move up through them as they grow. A size can be
marked as one plants can't be sold in (the Tissue Culture Cup), and has an optional size and Shopify description.

## Sub-features

- `pots-list` lists sizes in order with `Can be sold` / `Grow-on only` badges and dimensions.
- `pots-add` adds a size.
- `pots-reorder` moves a size up or down.
- `pots-edit` edits a size in place.
- `pots-delete` deletes a size after a browser confirm.

## How to get to it (user POV)

- More → Pot sizes (phones), or the `Pot sizes` tab (wider screens).
- URL `/orgs/<orgId>/pot-sizes`.

## Driving it with verify

Preconditions:

- Baseline: `Tissue Culture Cup` then `4 inch`.

- **List.** `page.goto(\`${app}/orgs/${orgId}/pot-sizes\`)`. Heading `Pot sizes`; `Tissue Culture Cup` shows
  `Grow-on only`, `4 inch` shows `Can be sold` and `4 in wide`.
- **Add.** In the `Add a pot size` card: `getByLabel('Name').fill('6 inch')`, `getByLabel('Diameter (inches)').fill('6')`,
  click `Add`. `6 inch` appears last with `Can be sold`.
- **Reorder.** Click `getByRole('button', { name: 'Move 6 inch up' })`. It's now above `4 inch`.
  Second view: `api('GET', \`/api/orgs/${orgId}/pot-sizes\`)` returns the new `sortOrder`.
- **Edit.** Click the size's `Edit`, change the name, `Save`. The list shows the new name.
- **Delete.** Register `page.once('dialog', (d) => d.accept())`, then click the size's `Delete`. It disappears.
- **Proof.** Shots after each step and a final ARIA snapshot of the list.

## Gotchas

- Delete uses `window.confirm`; Playwright dismisses dialogs unless you accept them, so the delete silently
  doesn't happen.
- Several `Edit`/`Delete` buttons share a name; scope to the size's row, e.g.
  `page.getByRole('listitem').filter({ hasText: '6 inch' }).getByRole('button', { name: 'Delete' })`.
- The `Add` form has the same field labels as an open edit form; edit one size at a time.
- A size in use by plants may refuse deletion; read the error banner rather than assuming success.
