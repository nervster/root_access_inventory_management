import { useState } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { useBatches, useMembership } from '../../api/hooks'
import { can } from '../../api/roles'
import { Permissions, type BatchDto } from '../../api/types'
import { Badge, Button, Card, ErrorBanner, Field, Input, LinkButton, Loading, PageHeader, Select } from '../../components/ui'
import { formatDay, formatMoney } from '../../lib/format'

type PlantCount = keyof BatchDto['plantCounts']

const COUNT_LABELS: [PlantCount, string][] = [
  ['growing', 'growing'],
  ['forSale', 'for sale'],
  ['held', 'held for orders'],
  ['returned', 'returned, to check'],
  ['sold', 'sold'],
  ['discarded', 'discarded'],
]

// from and to: the days received, both included ("2026-10-06").
const NO_FILTERS = { q: '', status: '', source: '', cost: '', from: '', to: '' }
type Filters = typeof NO_FILTERS

/** Numeric, so B-10000 comes after B-9999. */
const byCode = (a: BatchDto, b: BatchDto) => a.code.localeCompare(b.code, 'en', { numeric: true })

/** Every batch the nursery has received, A to Z by plant or in batch number order, with search and filters. */
export function BatchesPage() {
  const orgId = Number(useParams().orgId)
  const membership = useMembership(orgId)
  const batches = useBatches(orgId)
  const seesCost = can(membership, Permissions.FinancialsView)

  // The URL keeps a copy, so coming back from a batch finds the same list. The fields read from state,
  // because the router applies URL changes late enough to make the cursor jump while typing.
  const [searchParams, setSearchParams] = useSearchParams()
  const [filters, setFilters] = useState<Filters>(() => ({
    q: searchParams.get('q') ?? '',
    status: searchParams.get('status') ?? '',
    source: searchParams.get('source') ?? '',
    cost: searchParams.get('cost') ?? '',
    from: searchParams.get('from') ?? '',
    to: searchParams.get('to') ?? '',
  }))
  const [sort, setSort] = useState(() => searchParams.get('sort') ?? '')
  const change = (changed: Partial<Filters>, nextSort = sort) => {
    const next = { ...filters, ...changed }
    setFilters(next)
    setSort(nextSort)
    setSearchParams(Object.entries({ ...next, sort: nextSort }).filter(([, value]) => value !== ''), { replace: true })
  }

  const all = batches.data ?? []
  const shown = all.filter((batch) => matches(batch, filters, seesCost)) // the API lists them A to Z by plant
  if (sort === 'newest') shown.sort((a, b) => byCode(b, a))
  if (sort === 'oldest') shown.sort(byCode)
  const sources = [...new Set(all.flatMap((b) => b.source ?? []))].sort((a, b) => a.localeCompare(b))
  const filtering = Object.values(filters).some((value) => value !== '')

  return (
    <div className="space-y-4">
      <PageHeader
        title="Batches"
        subtitle="Plants that arrived together, e.g. a tissue-culture order."
        actions={
          can(membership, Permissions.InventoryEdit) && (
            <LinkButton to={`/orgs/${orgId}/batches/new`}>+ Receive batch</LinkButton>
          )
        }
      />
      {batches.isPending && <Loading />}
      <ErrorBanner error={batches.error} />
      {batches.data?.length === 0 && (
        <Card>
          <p className="text-sm text-stone-600 dark:text-stone-400">No batches yet. Receive your first batch to give each plant a barcode.</p>
        </Card>
      )}

      {all.length > 0 && (
        <>
          <div className="space-y-2">
            <Input
              type="search"
              value={filters.q}
              onChange={(e) => change({ q: e.target.value })}
              placeholder="Search plant, batch code, lab or notes"
              aria-label="Search batches"
            />
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
              <Select value={filters.status} onChange={(e) => change({ status: e.target.value })} aria-label="Plant status">
                <option value="">Any status</option>
                {COUNT_LABELS.map(([status, label]) => (
                  <option key={status} value={status}>
                    Has plants {label}
                  </option>
                ))}
              </Select>
              <Select value={filters.source} onChange={(e) => change({ source: e.target.value })} aria-label="Lab or seller">
                <option value="">Any lab or seller</option>
                {sources.map((source) => (
                  <option key={source}>{source}</option>
                ))}
              </Select>
              {seesCost && (
                <Select value={filters.cost} onChange={(e) => change({ cost: e.target.value })} aria-label="Cost">
                  <option value="">Any cost</option>
                  <option value="missing">No cost entered</option>
                </Select>
              )}
            </div>
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
              <Field label="Received from">
                <Input type="date" value={filters.from} max={filters.to || undefined} onChange={(e) => change({ from: e.target.value })} />
              </Field>
              <Field label="Received to">
                <Input type="date" value={filters.to} min={filters.from || undefined} onChange={(e) => change({ to: e.target.value })} />
              </Field>
              <div className="col-span-2 sm:col-span-1">
                <Field label="Sort by">
                  <Select value={sort} onChange={(e) => change({}, e.target.value)}>
                    <option value="">Plant name, A to Z</option>
                    <option value="newest">Batch number, newest first</option>
                    <option value="oldest">Batch number, oldest first</option>
                  </Select>
                </Field>
              </div>
            </div>
          </div>
          <div className="flex min-h-10 items-center justify-between gap-2">
            <p role="status" className="text-sm text-stone-600 dark:text-stone-400">
              {filtering ? `${shown.length} of ${all.length}` : all.length} batch{all.length === 1 ? '' : 'es'}
            </p>
            {filtering && (
              <Button variant="ghost" onClick={() => change(NO_FILTERS)}>
                Clear filters
              </Button>
            )}
          </div>
          {shown.length === 0 && (
            <Card>
              <p className="text-sm text-stone-600 dark:text-stone-400">No batches match.</p>
            </Card>
          )}
        </>
      )}

      <ul className="grid gap-3 sm:grid-cols-2">
        {shown.map((batch) => (
          <li key={batch.id}>
            <BatchCard orgId={orgId} batch={batch} seesCost={seesCost} />
          </li>
        ))}
      </ul>
    </div>
  )
}

/** Every word typed must appear somewhere in the batch, in any order: "dragon lab" finds Dragon Scales from Lab X. */
function matches(batch: BatchDto, { q, status, source, cost, from, to }: Filters, seesCost: boolean) {
  const text = [batch.plantName, batch.variegation, batch.code, batch.source, batch.notes].join(' ').toLowerCase()
  return (
    q.toLowerCase().split(/\s+/).every((word) => text.includes(word)) &&
    (status === '' || batch.plantCounts[status as PlantCount] > 0) &&
    (source === '' || batch.source === source) &&
    (cost !== 'missing' || !seesCost || batch.unitCostCents == null) &&
    (from === '' || batch.receivedOn >= from) &&
    (to === '' || batch.receivedOn <= to)
  )
}

function BatchCard({ orgId, batch, seesCost }: { orgId: number; batch: BatchDto; seesCost: boolean }) {
  const counts = COUNT_LABELS.filter(([status]) => batch.plantCounts[status] > 0)

  return (
    <Link
      to={`/orgs/${orgId}/batches/${batch.id}`}
      className="block rounded-xl border border-stone-200 bg-white p-4 shadow-sm hover:border-emerald-600 dark:border-stone-800 dark:bg-stone-900"
    >
      <p className="text-sm text-stone-500">
        {batch.code} · {formatDay(batch.receivedOn)}
        {batch.source && <> · {batch.source}</>}
      </p>
      <div className="mt-1 flex items-baseline justify-between gap-3">
        <p className="min-w-0 font-medium">
          {batch.plantName}
          {batch.variegation && <span className="text-stone-600 dark:text-stone-400"> {batch.variegation}</span>}
        </p>
        {seesCost && (
          <p className="shrink-0 text-sm">
            {batch.unitCostCents == null ? (
              <Badge tone="amber">No cost</Badge>
            ) : (
              <>
                <span className="font-semibold tabular-nums">{formatMoney(batch.unitCostCents)}</span> <span className="text-stone-500">each</span>
              </>
            )}
          </p>
        )}
      </div>
      <p className="mt-1 text-sm text-stone-600 dark:text-stone-400">
        {counts.length > 0 ? counts.map(([status, label]) => `${batch.plantCounts[status]} ${label}`).join(' · ') : 'No plants'}
      </p>
    </Link>
  )
}
