---------------------------- MODULE StockSync ----------------------------
(***************************************************************************)
(* Plant Stock ↔ Shopify stock for ONE SKU at the pickup location.        *)
(*                                                                         *)
(* Promise checked: every order a shopper can place on Shopify gets a real *)
(* plant (Plant Stock never logs "order item oversold"), and once things   *)
(* settle, every order handed over has a sold plant in Plant Stock.        *)
(*                                                                         *)
(* Each action names the code it models; see ../SKILL.md for the coverage  *)
(* table. One action = one database transaction or one Shopify call.       *)
(***************************************************************************)
EXTENDS Integers, FiniteSets

CONSTANTS
    Plants,              \* e.g. {p1, p2}
    NOrders,             \* orders shoppers may place, in placement order 1..NOrders
    AdminFulfill,        \* TRUE: staff may fulfill in Shopify admin ("handed over without scanning")
    SyncInFulfillGap,    \* TRUE: a stock sync may overlap FulfillOrder: be in flight across its Shopify call,
                         \* or start between that call and SellOrder (FulfillOrder doesn't take LockProductSync)
    OtherSyncTriggers    \* TRUE: syncs also come from photos, product syncs, the nightly drift check

Orders == 1..NOrders
NoOrder == 0

VARIABLES
    plant,       \* Plant Stock plants.status: growing | for_sale | held | sold
    holder,      \* plants.order_item_id, as the order it belongs to (NoOrder if none)
    onHand,      \* Shopify on_hand at the pickup location
    committed,   \* Shopify committed (ordered, not fulfilled or cancelled)
    sorder,      \* Shopify's order: none | open | cancelled | fulfilled
    psorder,     \* Plant Stock orders.status: none (not imported) | skipped | open | picked_up | cancelled
    oversold,    \* the import couldn't hold a plant for this order ("order item oversold")
    syncQueued,  \* a shopify.sync_stock job waiting to start (deduped: at most one, 00028)
    syncRead,    \* the running sync's StockToSync count, or -1 when none runs (LockProductSync)
    fulfill      \* shopify.fulfill_order job: idle | queued | shopifyDone | done

vars == <<plant, holder, onHand, committed, sorder, psorder, oversold, syncQueued, syncRead, fulfill>>

ForSale == {p \in Plants : plant[p] = "for_sale"}
Held    == {p \in Plants : plant[p] = "held"}
HeldBy(o) == {p \in Plants : plant[p] = "held" /\ holder[p] = o}

\* StockToSync (queries/shopify/product_sync.sql): for-sale (photographed) plus held plants.
StockCount == Cardinality(ForSale) + Cardinality(Held)

Init ==
    /\ plant = [p \in Plants |-> "growing"]
    /\ holder = [p \in Plants |-> NoOrder]
    /\ onHand = 0
    /\ committed = 0
    /\ sorder = [o \in Orders |-> "none"]
    /\ psorder = [o \in Orders |-> "none"]
    /\ oversold = [o \in Orders |-> FALSE]
    /\ syncQueued = FALSE
    /\ syncRead = -1
    /\ fulfill = [o \in Orders |-> "idle"]

\* Trigger queue_shopify_stock_sync_on_plant_change (00021): a change to a for_sale or held plant.
Enqueue == syncQueued' = TRUE

(* --- Staff in Plant Stock -------------------------------------------- *)

\* Mark for sale (POST /plants/mark-for-sale), with a photo already taken.
MarkForSale(p) ==
    /\ plant[p] = "growing"
    /\ plant' = [plant EXCEPT ![p] = "for_sale"]
    /\ Enqueue
    /\ UNCHANGED <<holder, onHand, committed, sorder, psorder, oversold, syncRead, fulfill>>

\* Pickup page: staff hand the order over; FulfillOrder is queued (pickup package).
StaffPickup(o) ==
    /\ psorder[o] = "open" /\ sorder[o] = "open"
    /\ psorder' = [psorder EXCEPT ![o] = "picked_up"]
    /\ fulfill' = [fulfill EXCEPT ![o] = "queued"]
    /\ UNCHANGED <<plant, holder, onHand, committed, sorder, oversold, syncQueued, syncRead>>

(* --- Shopify --------------------------------------------------------- *)

\* A shopper checks out: Shopify allows it while available (on hand − committed) > 0,
\* and moves the unit from available to committed. Orders are placed in order 1, 2, ...
Place(o) ==
    /\ sorder[o] = "none"
    /\ \A e \in Orders : e < o => sorder[e] # "none"
    /\ onHand - committed > 0
    /\ sorder' = [sorder EXCEPT ![o] = "open"]
    /\ committed' = committed + 1
    /\ UNCHANGED <<plant, holder, onHand, psorder, oversold, syncQueued, syncRead, fulfill>>

\* Cancelled in Shopify (or from My pickup, which asks Shopify): committed goes back to available.
ShopifyCancel(o) ==
    /\ sorder[o] = "open" /\ psorder[o] \in {"none", "open"}
    /\ sorder' = [sorder EXCEPT ![o] = "cancelled"]
    /\ committed' = committed - 1
    /\ UNCHANGED <<plant, holder, onHand, psorder, oversold, syncQueued, syncRead, fulfill>>

\* Fulfilled in Shopify admin without scanning: Shopify takes it off on hand and committed.
AdminFulfillInShopify(o) ==
    /\ AdminFulfill
    /\ sorder[o] = "open" /\ psorder[o] \in {"none", "open"}
    /\ sorder' = [sorder EXCEPT ![o] = "fulfilled"]
    /\ onHand' = onHand - 1
    /\ committed' = committed - 1
    /\ UNCHANGED <<plant, holder, psorder, oversold, syncQueued, syncRead, fulfill>>

(* --- Order import: shopify/orders.go importOrder, one transaction per order --- *)

NeedsImport(o) ==
    \/ psorder[o] = "none" /\ sorder[o] # "none"
    \/ psorder[o] = "open" /\ sorder[o] \in {"cancelled", "fulfilled"}

\* Shopify lists orders oldest first (default sort), so an import reaches them in placement order.
Import(o) ==
    /\ NeedsImport(o)
    /\ \A e \in Orders : e < o => ~NeedsImport(e)
    /\ \/ \* New and still open: createOrder → HoldPlants (oldest for-sale plant, or none: oversold).
          /\ psorder[o] = "none" /\ sorder[o] = "open"
          /\ psorder' = [psorder EXCEPT ![o] = "open"]
          /\ IF ForSale = {}
               THEN /\ oversold' = [oversold EXCEPT ![o] = TRUE]
                    /\ UNCHANGED <<plant, holder, syncQueued>>
               ELSE \E p \in ForSale :
                    /\ plant' = [plant EXCEPT ![p] = "held"]
                    /\ holder' = [holder EXCEPT ![p] = o]
                    /\ Enqueue
                    /\ UNCHANGED oversold
       \/ \* "over before Plant Stock saw it: nothing to hold"
          /\ psorder[o] = "none" /\ sorder[o] \in {"cancelled", "fulfilled"}
          /\ psorder' = [psorder EXCEPT ![o] = "skipped"]
          /\ UNCHANGED <<plant, holder, oversold, syncQueued>>
       \/ \* cancelInPlantStock → ReleaseOrder; queueOrderStockSyncs
          /\ psorder[o] = "open" /\ sorder[o] = "cancelled"
          /\ psorder' = [psorder EXCEPT ![o] = "cancelled"]
          /\ plant' = [p \in Plants |-> IF p \in HeldBy(o) THEN "for_sale" ELSE plant[p]]
          /\ holder' = [p \in Plants |-> IF p \in HeldBy(o) THEN NoOrder ELSE holder[p]]
          /\ Enqueue
          /\ UNCHANGED oversold
       \/ \* fulfilled in Shopify: SellOrder in the same transaction
          /\ psorder[o] = "open" /\ sorder[o] = "fulfilled"
          /\ psorder' = [psorder EXCEPT ![o] = "picked_up"]
          /\ plant' = [p \in Plants |-> IF p \in HeldBy(o) THEN "sold" ELSE plant[p]]
          /\ Enqueue
          /\ UNCHANGED <<holder, oversold>>
    /\ UNCHANGED <<onHand, committed, sorder, syncRead, fulfill>>

(* --- FulfillOrder (shopify/orders.go): Shopify first, then SellOrder, separate steps --- *)

FulfillOnShopify(o) ==
    /\ fulfill[o] = "queued"
    /\ SyncInFulfillGap \/ syncRead = -1
    /\ IF sorder[o] = "open"
         THEN /\ sorder' = [sorder EXCEPT ![o] = "fulfilled"]
              /\ onHand' = onHand - 1
              /\ committed' = committed - 1
         ELSE UNCHANGED <<sorder, onHand, committed>>   \* already fulfilled: fine
    /\ fulfill' = [fulfill EXCEPT ![o] = "shopifyDone"]
    /\ UNCHANGED <<plant, holder, psorder, oversold, syncQueued, syncRead>>

SellOrder(o) ==
    /\ fulfill[o] = "shopifyDone"
    /\ plant' = [p \in Plants |-> IF p \in HeldBy(o) THEN "sold" ELSE plant[p]]
    /\ fulfill' = [fulfill EXCEPT ![o] = "done"]
    /\ Enqueue
    /\ UNCHANGED <<holder, onHand, committed, sorder, psorder, oversold, syncRead>>

(* --- Stock sync job: shopify/stock.go SyncStock --------------------- *)

InFulfillGap == \E o \in Orders : fulfill[o] = "shopifyDone"

\* Claims the job, takes LockProductSync and reads StockToSync, all in one transaction.
SyncClaim ==
    /\ syncQueued /\ syncRead = -1
    /\ SyncInFulfillGap \/ ~InFulfillGap
    /\ syncQueued' = FALSE
    /\ syncRead' = StockCount
    /\ UNCHANGED <<plant, holder, onHand, committed, sorder, psorder, oversold, fulfill>>

\* inventorySetQuantities on_hand := the count read (changeFromQuantity null), then commit.
SyncWrite ==
    /\ syncRead # -1
    /\ onHand' = syncRead
    /\ syncRead' = -1
    /\ UNCHANGED <<plant, holder, committed, sorder, psorder, oversold, syncQueued, fulfill>>

\* The Shopify call fails: rolled back, retried later.
SyncFail ==
    /\ syncRead # -1
    /\ syncRead' = -1
    /\ syncQueued' = TRUE
    /\ UNCHANGED <<plant, holder, onHand, committed, sorder, psorder, oversold, fulfill>>

OtherTrigger ==
    /\ OtherSyncTriggers /\ ~syncQueued
    /\ syncQueued' = TRUE
    /\ UNCHANGED <<plant, holder, onHand, committed, sorder, psorder, oversold, syncRead, fulfill>>

Next ==
    \/ \E p \in Plants : MarkForSale(p)
    \/ \E o \in Orders : Place(o) \/ ShopifyCancel(o) \/ AdminFulfillInShopify(o) \/ Import(o)
                         \/ StaffPickup(o) \/ FulfillOnShopify(o) \/ SellOrder(o)
    \/ SyncClaim \/ SyncWrite \/ SyncFail \/ OtherTrigger

Spec == Init /\ [][Next]_vars

(* --- Properties ------------------------------------------------------ *)

TypeOK ==
    /\ plant \in [Plants -> {"growing", "for_sale", "held", "sold"}]
    /\ holder \in [Plants -> Orders \cup {NoOrder}]
    /\ sorder \in [Orders -> {"none", "open", "cancelled", "fulfilled"}]
    /\ psorder \in [Orders -> {"none", "skipped", "open", "picked_up", "cancelled"}]
    /\ fulfill \in [Orders -> {"idle", "queued", "shopifyDone", "done"}]
    /\ syncQueued \in BOOLEAN
    /\ committed \in Nat

\* Every order Shopify accepted got a real plant.
NoOversold == \A o \in Orders : ~oversold[o]

\* Nothing left to do: no job waiting or running, every Shopify change imported.
Quiet ==
    /\ ~syncQueued /\ syncRead = -1
    /\ \A o \in Orders : fulfill[o] \in {"idle", "done"} /\ ~NeedsImport(o)

\* Once quiet, Plant Stock has sold a plant for every order handed over, and Shopify's
\* available count is exactly Plant Stock's for-sale plants.
SettlesConsistent ==
    Quiet =>
        /\ Cardinality({p \in Plants : plant[p] = "sold"}) = Cardinality({o \in Orders : sorder[o] = "fulfilled"})
        /\ onHand - committed = Cardinality(ForSale)
=============================================================================
