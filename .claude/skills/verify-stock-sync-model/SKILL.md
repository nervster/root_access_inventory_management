---
name: verify-stock-sync-model
description: TLA+ model check of Plant Stock's Shopify stock sync against order import, pickup/FulfillOrder, cancellation and the job queue. Use when a change touches StockToSync, SyncStock, FulfillOrder, importOrder, HoldPlants/SellOrder/ReleaseOrder, the plant stock-sync trigger, or job dedupe, to check that no shopper can order a plant that doesn't exist.
---

# Verify the stock-sync model

**Promise.** Every order a shopper can place on Shopify gets a real plant, and once the jobs settle,
Plant Stock has sold a plant for every order handed over.
**Harm if broken.** Shopify shows a plant that's already gone, a second customer buys it, and the
import logs "order item oversold"; or Plant Stock keeps offering a plant that was handed over.

Tests can't reach this: the bugs need a stock-sync job, an order import and a fulfillment to run in a
particular order across two workers and Shopify. `model/StockSync.tla` checks every order of those
steps for a small nursery (2 plants, 3 orders, one SKU).

## Run it

```sh
.claude/skills/verify-stock-sync-model/bin/check              # the gate (Scoped config); ~2 s
.claude/skills/verify-stock-sync-model/bin/check AdminFulfill # known finding 1
.claude/skills/verify-stock-sync-model/bin/check FulfillGap   # known finding 2
```

Needs Java 11+. Downloads TLA+ tools 1.7.4 to `~/.cache/tla/` on first use (checksum pinned).
Exit 0 = PASS, 1 = an invariant is violated (prints the steps; full trace in the log), 2 = TLC didn't run.
Read every result (violation or pass) with the pstack `/statechart` skill: it turns a violation into its
shortest path in plain words, and a pass into a chart of the states.

Expected today (checked at commit `0378d3b`, 2026-12-13):

| Config | Result | States |
|---|---|---|
| `Scoped` | PASS | 3,275 distinct, search complete |
| `AdminFulfill` | FAIL: `SettlesConsistent` | finding 1 |
| `FulfillGap` | FAIL: `NoOversold` | finding 2 |

`Scoped` is the gate: it must pass. It assumes the two known gaps away (see below). The finding configs
fail until the code is fixed. If one starts passing, the finding may be fixed: confirm in the code, then
update this file. Don't edit the model to make a config pass.

## Known findings (in the code at `0378d3b`, not fixed)

1. **Fulfilled in Shopify before Plant Stock imports it** (`AdminFulfill`). Steps: two plants for sale,
   synced (on hand 2) → a shopper orders → staff fulfill it in Shopify admin (on hand 1) → the import sees
   an order that's already over and skips it (`importOrder`: "over before Plant Stock saw it: nothing to
   hold"). Its plant stays `for_sale` in Plant Stock for good, and the next stock sync puts it back on
   Shopify. Likeliest when the worker is down or behind.
2. **A stock sync overlapping FulfillOrder** (`FulfillGap`). Steps: plant ordered and held → staff press
   Pickup → a stock sync reads the count (1, held plants count) → `FulfillOrder` fulfills on Shopify
   (on hand 0, committed 0) → the sync writes 1 → Shopify shows 1 available → a second shopper orders →
   the import holds nothing ("order item oversold"). `SyncStock` holds `LockProductSync`, but
   `FulfillOrder` doesn't take it. A sync starting between the Shopify call and `SellOrder` does the same;
   a failed `SellOrder` waiting to retry widens that window.

## Coverage (what each part of the model stands for)

| Model | Code |
|---|---|
| `StockCount` | `StockToSync` in `backend/internal/db/queries/shopify/product_sync.sql` (for-sale **with photo** + held) |
| `SyncClaim` / `SyncWrite` / `SyncFail` | `SyncStock`, `stockSync.run`, `setOnHand` in `backend/internal/shopify/stock.go`; `ClaimJobs`/`RetryJob` in `backend/internal/db/queries/jobs/jobs.sql` |
| `syncQueued` (one waiting job) | `jobs_waiting_once_idx` (migration `00028`), `EnqueueJob ... ON CONFLICT DO NOTHING` |
| `Enqueue` on plant changes | `queue_shopify_stock_sync_on_plant_change` (migration `00021`, for_sale or held) |
| `Import` | `importOrder`, `createOrder`, `cancelInPlantStock` in `backend/internal/shopify/orders.go`; `HoldPlants`, `SellOrder`, `ReleaseOrder` in `backend/internal/db/queries/orders/orders.sql` |
| `FulfillOnShopify` / `SellOrder` | `FulfillOrder`, `fulfillOnShopify` in `backend/internal/shopify/orders.go` |
| `StaffPickup` | the Pickup page marking an order picked up and queueing `shopify.fulfill_order` |
| `Place`, `ShopifyCancel`, `AdminFulfillInShopify` | Shopify: orders allowed while on hand − committed > 0; cancel returns committed; fulfillment takes from on hand and committed |
| `OtherTrigger` | other sync sources: photo trigger (`00037`), product sync, nightly drift check |

One model action = one database transaction or one Shopify call, as in the code.

**Synced at commit `0378d3b`.** When any file above changes after that commit, re-read the changed code
against the table, update the matching action if the behavior changed, run all three configs, and only
then move this commit forward. A change that only renames things still needs the table updated.

## Telling a real bug from a modeling error

- Map each step of the trace to the table's code. If every step is something the code really allows
  in that order, it's a real bug: report it with the steps in Plant Stock's words. Don't weaken an
  invariant or add a guard to the model to make it pass, and don't change product code unless asked.
- If a step does something the code can't (e.g. an import out of placement order, a sync running while
  another holds `LockProductSync`), the model is wrong: fix the action and say so.
- `ERROR` (exit 2) is a tool or parse problem, not a result.

## Scope and assumptions

Covered: one SKU at one pickup location; 2 plants, 3 single-unit orders; stock sync jobs with
dedupe, retry and the product lock; order import (new, cancelled, fulfilled in Shopify); Pickup →
FulfillOrder; Shopify's on hand/committed. A pass covers these bounds only.

Assumed: every for-sale plant has a photo; an import handles orders oldest first (Shopify's default
`PROCESSED_AT` sort) and one import's per-order transactions don't interleave with another import's;
Shopify denies checkout when nothing is available; sync writes reach Shopify in the order they run.

Left out: the plant picker (chosen plants, cart holds), staff taking plants off sale, discards and
repots (these lag Shopify by design until the next sync), returns, multi-unit lines, several SKUs or
locations, the drift check's own logic, product (SKU) sync, and Shopify webhooks' delivery.
