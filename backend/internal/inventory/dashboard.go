package inventory

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/nervster/root_access_inventory_management/backend/internal/db"
	"github.com/nervster/root_access_inventory_management/backend/internal/db/dbgen"
	"github.com/nervster/root_access_inventory_management/backend/internal/organization"
	"github.com/nervster/root_access_inventory_management/backend/internal/platform/web"
)

// Dashboard is the nursery's inventory at a glance.
type Dashboard struct {
	Statuses  dbgen.PlantStatusCountsRow
	Readiness dbgen.SaleReadinessRow
	PotSizes  []dbgen.PlantsPerPotSizeRow
}

func (s *Store) Dashboard(ctx context.Context, orgID int64) (d Dashboard, err error) {
	err = db.InTenant(ctx, s.conn, orgID, func(q *dbgen.Queries) error {
		if d.Statuses, err = q.PlantStatusCounts(ctx, orgID); err != nil {
			return err
		}
		if d.Readiness, err = q.SaleReadiness(ctx, orgID); err != nil {
			return err
		}
		d.PotSizes, err = q.PlantsPerPotSize(ctx, orgID)
		return err
	})
	return d, err
}

type dashboardResponse struct {
	Plants            plantCountsJSON       `json:"plants"`
	Last30Days        last30DaysJSON        `json:"last30Days"`
	ForSaleValueCents int64                 `json:"forSaleValueCents"` // the prices of everything for sale now
	ReadyToMark       int64                 `json:"readyToMark"`       // growing, in a sellable pot, priced
	NeedsPrice        int64                 `json:"needsPrice"`        // growing, in a sellable pot, no price yet
	PotSizes          []potSizePipelineJSON `json:"potSizes"`          // smallest first: the growth pipeline
	Profit            *possibleProfitJSON   `json:"profit,omitempty"`  // only for roles with financials.view
}

// possibleProfitJSON is what selling everything for sale now would earn. Plants missing a cost or a
// price are left out of the first three.
type possibleProfitJSON struct {
	Plants     int64 `json:"plants"`
	CostCents  int64 `json:"costCents"`
	ValueCents int64 `json:"valueCents"`
	NeedsCost  int64 `json:"needsCost"` // for sale, but their batch has no cost
}

type last30DaysJSON struct {
	Received  int64 `json:"received"`
	Discarded int64 `json:"discarded"`
}

type potSizePipelineJSON struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Sellable bool   `json:"sellable"`
	Growing  int64  `json:"growing"`
	ForSale  int64  `json:"forSale"`
}

// dashboard handles GET /dashboard.
func (h handler) dashboard(c *gin.Context) {
	access := organization.CurrentAccess(c)
	d, err := h.store.Dashboard(c.Request.Context(), access.OrganizationID)
	if err != nil {
		web.FailInternal(c, err)
		return
	}
	response := dashboardResponse{
		Plants:            plantCountsJSON{Growing: d.Statuses.Growing, ForSale: d.Statuses.ForSale, Held: d.Statuses.Held, Returned: d.Statuses.Returned, Sold: d.Statuses.Sold, Discarded: d.Statuses.Discarded},
		Last30Days:        last30DaysJSON{Received: d.Statuses.ReceivedLast30Days, Discarded: d.Statuses.DiscardedLast30Days},
		ForSaleValueCents: d.Readiness.ForSaleValueCents,
		ReadyToMark:       d.Readiness.ReadyToMark,
		NeedsPrice:        d.Readiness.NeedsPrice,
		PotSizes:          make([]potSizePipelineJSON, len(d.PotSizes)),
	}
	for i, ps := range d.PotSizes {
		response.PotSizes[i] = potSizePipelineJSON(ps)
	}
	if organization.Has(access.Role, organization.FinancialsView) {
		response.Profit = &possibleProfitJSON{
			Plants:     d.Readiness.ProfitPlants,
			CostCents:  d.Readiness.ProfitCostCents,
			ValueCents: d.Readiness.ProfitValueCents,
			NeedsCost:  d.Readiness.NeedsCost,
		}
	}
	c.JSON(http.StatusOK, response)
}
