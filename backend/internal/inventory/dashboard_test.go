package inventory

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestDashboard(t *testing.T) {
	n := newRepotNursery(t) // 5 Dragon Scales (IT-ABDS-000001 to 5) in the Tissue Culture Cup
	dashboard := func() dashboardResponse {
		var d dashboardResponse
		_ = json.Unmarshal(n.expect("viewer", "GET", "/api/orgs/{org}/dashboard", "", 200).Body.Bytes(), &d)
		return d
	}

	if d := dashboard(); d.Plants.Growing != 5 || d.ReadyToMark != 0 || d.Last30Days.Received != 5 {
		t.Errorf("at the start: %+v, want 5 growing, none ready (all in the unsellable cup)", d)
	}

	// 4 move to the Small Cup, 1 is discarded; 2 of the 4 go on sale (their SKU has no price yet).
	n.repot(fmt.Sprintf(`{"potSizeId":%d,"barcodes":["IT-ABDS-000001","IT-ABDS-000002","IT-ABDS-000003","IT-ABDS-000004"]}`, n.small.ID), 200)
	n.expect("staff", "POST", "/api/orgs/{org}/plants/discard", `{"barcodes":["IT-ABDS-000005"]}`, 200)
	n.markForSale(`{"barcodes":["IT-ABDS-000001","IT-ABDS-000002"]}`, 200)

	d := dashboard()
	if d.Plants != (plantCountsJSON{Growing: 2, ForSale: 2, Discarded: 1}) || d.Last30Days.Discarded != 1 {
		t.Errorf("plants = %+v (discarded in 30 days: %d), want 2 growing, 2 for sale, 1 discarded", d.Plants, d.Last30Days.Discarded)
	}
	if d.ReadyToMark != 2 || d.NeedsPrice != 2 || d.ForSaleValueCents != 0 {
		t.Errorf("ready %d, needs price %d, value %d; want 2 ready, 2 needing a price, $0 (unpriced)", d.ReadyToMark, d.NeedsPrice, d.ForSaleValueCents)
	}

	// Priced at $45: nothing needs a price, and the for-sale value counts them.
	n.setVariant("owner", n.product(dragonScale).ID, n.small.ID, `{"priceCents":4500}`, 200)
	if d := dashboard(); d.NeedsPrice != 0 || d.ForSaleValueCents != 9000 {
		t.Errorf("after pricing: needs price %d, value %d; want 0 and 9000", d.NeedsPrice, d.ForSaleValueCents)
	}

	pipeline := map[string]potSizePipelineJSON{}
	for _, ps := range dashboard().PotSizes {
		pipeline[ps.Name] = ps
	}
	if pipeline["Tissue Culture Cup"].Growing != 0 || pipeline["Small Cup"].Growing != 2 || pipeline["Small Cup"].ForSale != 2 {
		t.Errorf("pipeline = %+v, want Small Cup: 2 growing + 2 for sale", pipeline)
	}

	var rival dashboardResponse
	_ = json.Unmarshal(n.expect("rival", "GET", "/api/orgs/{org}/dashboard", "", 200).Body.Bytes(), &rival)
	if rival.Plants != (plantCountsJSON{}) || len(rival.PotSizes) != 0 {
		t.Errorf("the other nursery's dashboard = %+v, want it empty", rival)
	}
}

func TestDashboardPossibleProfit(t *testing.T) {
	n := newRepotNursery(t) // 5 growing Dragon Scales in a batch with no cost
	profit := func() possibleProfitJSON {
		t.Helper()
		var d dashboardResponse
		_ = json.Unmarshal(n.expect("owner", "GET", "/api/orgs/{org}/dashboard", "", 200).Body.Bytes(), &d)
		if d.Profit == nil {
			t.Fatal("the owner's dashboard has no profit")
		}
		return *d.Profit
	}

	// Two of the five go on sale at $45, before anyone enters what the batch cost.
	n.repot(fmt.Sprintf(`{"potSizeId":%d,"batchId":%d}`, n.small.ID, n.batch.ID), 200)
	n.markForSale(`{"barcodes":["IT-ABDS-000001","IT-ABDS-000002"]}`, 200)
	n.setVariant("owner", n.product(dragonScale).ID, n.small.ID, `{"priceCents":4500}`, 200)
	if got := profit(); got != (possibleProfitJSON{NeedsCost: 2}) {
		t.Errorf("without a cost: %+v, want nothing counted and 2 needing a cost", got)
	}

	// At $12 each, only the two for sale count, not the three still growing.
	n.expect("owner", "PATCH", fmt.Sprintf("/api/orgs/{org}/batches/%d", n.batch.ID), `{"unitCostCents":1200}`, 200)
	if got := profit(); got != (possibleProfitJSON{Plants: 2, CostCents: 2400, ValueCents: 9000}) {
		t.Errorf("with a cost: %+v, want 2 plants costing 2400 and selling for 9000", got)
	}

	// One moves to a pot whose SKU has no price: its cost leaves the total along with its price.
	n.repot(fmt.Sprintf(`{"potSizeId":%d,"barcodes":["IT-ABDS-000002"]}`, n.medium.ID), 200)
	if got := profit(); got != (possibleProfitJSON{Plants: 1, CostCents: 1200, ValueCents: 4500}) {
		t.Errorf("with one unpriced: %+v, want only the priced plant", got)
	}

	if body := n.expect("staff", "GET", "/api/orgs/{org}/dashboard", "", 200).Body.String(); strings.Contains(body, "profit") || strings.Contains(body, "costCents") {
		t.Errorf("staff response contains financials: %s", body)
	}
}
