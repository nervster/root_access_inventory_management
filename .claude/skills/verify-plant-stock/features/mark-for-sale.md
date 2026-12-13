# Mark for sale and price

When plants are ready, staff put them on sale. Plants in a pot that can be sold become for sale; each new kind
(plant name, variegation, pot size) gets its own product variant and SKU, which an Owner prices on Products.
Plants still in a grow-on pot are skipped and counted.

## Sub-features

- `sale-batch` marks a whole batch for sale from its page.
- `sale-skip-unsellable` reports plants still in a pot that can't be sold.
- `sale-scanned` marks or takes scanned plants off sale from Scan.
- `products-list` lists products with price and stock per pot size.
- `products-price` sets a variant's price (and SKU).

## How to get to it (user POV)

- Batch page → `Put the batch up for sale` → `Mark for sale`.
- Scan → scanned plants → mark for sale / take off sale.
- Products (under More on phones) → a product → `Set price`.

## Driving it with verify

Preconditions:

- A batch exists (see receive-batch). New batches start in `Tissue Culture Cup`, which can't be sold.

- **Skipped plants.** On the batch page click `Mark for sale`. Result `Marked 0` and
  `3 are still in a pot that can't be sold.`
- **Repot the batch.** `getByLabel('New pot size').selectOption({ label: '4 inch' })`, click `Move`. `Moved 3`.
- **Mark.** Click `Mark for sale` again. `Marked 3`, and the new variant (Monstera deliciosa, 4 inch) is listed.
- **Products.** Go to `${app}/orgs/${orgId}/products`. Heading `Products`; the product shows stock 3 and `No price`.
- **Price.** Click `Set price`, fill `Price ($)` with `24.00`, save. The variant shows `$24.00`.
  Second view: `api('GET', \`/api/orgs/${orgId}/products\`)` has the price in cents (`2400`).
- **Jobs.** With Shopify off, no Shopify sync should be queued; check `sql("SELECT type, status FROM jobs")` and
  report what's there rather than assuming.
- **Proof.** Shots of the batch result, the products list before and after pricing, and an ARIA snapshot.

## Gotchas

- Money is integer cents in the API; the UI shows dollars.
- Only Owners see costs; prices and listings need the listings permission (the verify user has both).
- Shopify sync can't be verified with this skill. Say so in the PR.
- The `Set price` form's save button text and the `jobs` column names weren't checked when this was written;
  confirm them on the first drive and fix this file.
