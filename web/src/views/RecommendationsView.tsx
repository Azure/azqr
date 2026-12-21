import { useMemo, useRef } from 'react'
import { Link as RouterLink } from 'react-router-dom'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import { Box, Button, Chip, Divider, Drawer, IconButton, Link, Stack, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material'
import CloseIcon from '@mui/icons-material/Close'
import { api, type Recommendation, type RecommendationGroup } from '../api/client'
import { DataTable, pagingParams } from '../components/DataTable'
import { FilterSelect, SearchBox } from '../components/Filters'
import { FilterChips, type ActiveFilter } from '../components/FilterChips'
import { ErrorState, ImpactChip, Loading } from '../components/common'
import { lastSegment } from '../format'
import { optionLabel, optionValue, subscriptionOptions, withCounts, type Option } from '../filterOptions'
import { useDebounced } from '../useDebounced'
import { useSessionId } from './SessionLayout'
import { usePageTitle } from '../usePageTitle'
import { tableDefaults, tableFromUrl, tableToUrl, useUrlState } from '../useUrlState'

const none: string[] = []
const defaults = {
  impact: none,
  category: none,
  source: none,
  resourceType: none,
  subscriptionId: none,
  resourceGroup: none,
  recommendationId: '',
  search: '',
  open: '',
  // view is '' (one row per finding) or 'grouped' (one row per recommendation).
  view: '',
  ...tableDefaults,
  // The grouped table keeps its own paging and sorting under a g. prefix.
  'g.page': tableDefaults.page,
  'g.size': tableDefaults.size,
  'g.sort': tableDefaults.sort,
}

type MultiKey = 'impact' | 'category' | 'source' | 'resourceType' | 'subscriptionId' | 'resourceGroup'
const multiFilters: { key: MultiKey; label: string }[] = [
  { key: 'impact', label: 'Impact' },
  { key: 'category', label: 'Category' },
  { key: 'source', label: 'Source' },
  { key: 'resourceType', label: 'Resource type' },
  { key: 'subscriptionId', label: 'Subscription' },
  { key: 'resourceGroup', label: 'Resource group' },
]
// A filter change resets both modes to their first page.
const resetPages = { page: 0, 'g.page': 0 }
// Clear all keeps the view mode, sorting and page size.
const cleared = { impact: none, category: none, source: none, resourceType: none, subscriptionId: none, resourceGroup: none, recommendationId: '', search: '', ...resetPages }

// rowKey identifies a recommendation row in the open= URL param.
const rowKey = (r: Recommendation) => `${r.recommendationId}|${r.resourceId}`

export function RecommendationsView() {
  usePageTitle('Recommendations')
  const id = useSessionId()
  const [ui, setUi] = useUrlState(defaults)
  const { search, impact, category, source, resourceType, subscriptionId, resourceGroup, recommendationId } = ui
  const grouped = ui.view === 'grouped'
  const table = tableFromUrl(ui)
  const groupTable = tableFromUrl({ page: ui['g.page'], size: ui['g.size'], sort: ui['g.sort'] })
  const debounced = useDebounced(search)

  const filters = useQuery({ queryKey: ['filters', id], queryFn: () => api.filters(id) })
  const f = { impact, category, source, resourceType, subscriptionId, resourceGroup, recommendationId, search: debounced }
  const list = useQuery({
    queryKey: ['recommendations', id, f, table],
    queryFn: () => api.recommendations(id, { ...f, ...pagingParams(table) }),
    placeholderData: keepPreviousData,
    enabled: !grouped,
  })
  const groups = useQuery({
    queryKey: ['recommendation-groups', id, f, groupTable],
    queryFn: () => api.recommendationGroups(id, { ...f, ...pagingParams(groupTable) }),
    placeholderData: keepPreviousData,
    enabled: grouped,
  })

  // A filter change and its page reset land in one history entry.
  const filter = (key: MultiKey) => (v: string[]) => setUi({ [key]: v, ...resetPages })
  const searchRef = useRef<HTMLInputElement>(null)

  const facets = filters.data?.facets?.recommendations
  const options: Record<MultiKey, Option[] | undefined> = {
    impact: withCounts(filters.data?.impacts, facets?.impact),
    category: withCounts(filters.data?.categories, facets?.category),
    source: withCounts(filters.data?.sources, facets?.source),
    resourceType: withCounts(filters.data?.resourceTypes, facets?.resourceType),
    subscriptionId: withCounts(subscriptionOptions(filters.data?.subscriptions), facets?.subscriptionId),
    resourceGroup: withCounts(filters.data?.resourceGroups, facets?.resourceGroup),
  }
  const active: ActiveFilter[] = [
    ...(search ? [{ key: 'search', label: 'Search', value: search }] : []),
    ...multiFilters.flatMap(({ key, label }) =>
      ui[key].map((value) => {
        const o = options[key]?.find((x) => optionValue(x) === value)
        return { key, label, value, valueLabel: o ? optionLabel(o) : undefined }
      }),
    ),
    ...(recommendationId ? [{ key: 'recommendationId', label: 'Recommendation', value: recommendationId }] : []),
  ]
  const remove = (a: ActiveFilter) =>
    setUi(a.key === 'search' || a.key === 'recommendationId' ? { [a.key]: '', ...resetPages } : { [a.key]: ui[a.key as MultiKey].filter((v) => v !== a.value), ...resetPages })
  // A row that is not on the current page leaves the drawer closed.
  const open = (ui.open && list.data?.items.find((r) => rowKey(r) === ui.open)) || null
  const base = `/sessions/${encodeURIComponent(id)}`

  const columns = useMemo<ColumnDef<Recommendation>[]>(
    () => [
      { id: 'impact', header: 'Impact', cell: ({ row }) => <ImpactChip impact={row.original.impact} /> },
      { id: 'recommendation_id', header: 'Recommendation', cell: ({ row }) => row.original.recommendation },
      { id: 'category', header: 'Category', cell: ({ row }) => row.original.category },
      {
        id: 'name',
        header: 'Resource',
        cell: ({ row }) => (
          <Link
            component={RouterLink}
            to={`${base}/resources/detail?resourceId=${encodeURIComponent(row.original.resourceId)}`}
            title={row.original.resourceId}
          >
            {row.original.name || lastSegment(row.original.resourceId)}
          </Link>
        ),
      },
      { id: 'resource_type', header: 'Type', cell: ({ row }) => row.original.resourceType },
      { id: 'resource_group', header: 'Resource group', cell: ({ row }) => row.original.resourceGroup },
      { id: 'source', header: 'Source', cell: ({ row }) => row.original.source },
    ],
    [base],
  )

  const groupColumns = useMemo<ColumnDef<RecommendationGroup>[]>(
    () => [
      { id: 'impact', header: 'Impact', cell: ({ row }) => <ImpactChip impact={row.original.impact} /> },
      { id: 'recommendation', header: 'Recommendation', cell: ({ row }) => row.original.recommendation },
      { id: 'category', header: 'Category', cell: ({ row }) => row.original.category },
      { id: 'resource_type', header: 'Resource type', cell: ({ row }) => row.original.resourceType },
      { id: 'source', header: 'Source', enableSorting: false, cell: ({ row }) => row.original.source },
      { id: 'impacted', header: 'Impacted', cell: ({ row }) => row.original.impactedResources },
    ],
    [],
  )
  const current = grouped ? groups : list

  return (
    <>
      <Stack direction="row" spacing={1.5} useFlexGap sx={{ mb: 2, flexWrap: 'wrap' }}>
        <ToggleButtonGroup
          exclusive
          size="small"
          aria-label="Group recommendations"
          value={grouped ? 'grouped' : 'findings'}
          onChange={(_, v: string | null) => v && setUi({ view: v === 'grouped' ? 'grouped' : '', ...resetPages })}
        >
          <ToggleButton value="findings">By finding</ToggleButton>
          <ToggleButton value="grouped">By recommendation</ToggleButton>
        </ToggleButtonGroup>
        <SearchBox value={search} inputRef={searchRef} onChange={(v) => setUi({ search: v, ...resetPages }, { replace: true })} />
        {multiFilters.map(({ key, label }) => (
          <FilterSelect key={key} multiple label={label} value={ui[key]} options={options[key]} onChange={filter(key)} />
        ))}
      </Stack>
      <FilterChips filters={active} onRemove={remove} onClearAll={() => setUi(cleared)} fallbackFocus={searchRef} />
      {current.error ? (
        <ErrorState error={current.error} />
      ) : grouped ? (
        !groups.data ? (
          <Loading />
        ) : (
          <DataTable
            label="Recommendations by recommendation"
            columns={groupColumns}
            rows={groups.data.items}
            total={groups.data.total}
            state={groupTable}
            onChange={(t) => {
              const g = tableToUrl(t)
              setUi({ 'g.page': g.page, 'g.size': g.size, 'g.sort': g.sort })
            }}
            loading={groups.isFetching}
            onRowClick={(g) => setUi({ recommendationId: g.recommendationId, view: '', page: 0 })}
            rowLabel={(g) => `Show impacted resources: ${g.recommendation}, ${g.impactedResources}`}
          />
        )
      ) : !list.data ? (
        <Loading />
      ) : (
        <DataTable
          label="Recommendations"
          columns={columns}
          rows={list.data.items}
          total={list.data.total}
          state={table}
          onChange={(t) => setUi(tableToUrl(t))}
          loading={list.isFetching}
          onRowClick={(r) => setUi({ open: rowKey(r) })}
          rowLabel={(r) => `Open details: ${r.recommendation}, ${r.name || lastSegment(r.resourceId)}`}
        />
      )}
      <RecommendationDrawer rec={grouped ? null : open} base={base} onClose={() => setUi({ open: '' })} />
    </>
  )
}

export function RecommendationDrawer({ rec, base, onClose }: { rec: Recommendation | null; base: string; onClose: () => void }) {
  return (
    <Drawer anchor="right" open={!!rec} onClose={onClose} PaperProps={{ sx: { width: { xs: '100%', sm: 480 }, p: 3 } }}>
      {rec && (
        <Stack spacing={2} role="region" aria-label="Recommendation detail">
          <Box sx={{ display: 'flex', alignItems: 'flex-start', gap: 1 }}>
            <Typography variant="h2" component="h2" sx={{ flexGrow: 1 }}>
              {rec.recommendation}
            </Typography>
            {/* eslint-disable-next-line jsx-a11y-x/no-autofocus -- the drawer is modal; focus moves into it on open (WAI-ARIA dialog pattern) */}
            <IconButton onClick={onClose} aria-label="Close detail" autoFocus>
              <CloseIcon />
            </IconButton>
          </Box>
          <Stack direction="row" spacing={1}>
            <ImpactChip impact={rec.impact} />
            <Chip size="small" variant="outlined" label={rec.category} />
            <Chip size="small" variant="outlined" label={rec.source} />
          </Stack>
          {rec.longDescription && <Typography>{rec.longDescription}</Typography>}
          {rec.potentialBenefits && (
            <Box>
              <Typography variant="subtitle2">Potential benefits</Typography>
              <Typography>{rec.potentialBenefits}</Typography>
            </Box>
          )}
          <Divider />
          <Box>
            <Typography variant="subtitle2">Resource</Typography>
            <Typography sx={{ wordBreak: 'break-all' }}>{rec.resourceId}</Typography>
            <Typography variant="body2" color="text.secondary">
              {rec.resourceType} · {rec.resourceGroup}
            </Typography>
          </Box>
          {rec.learn && (
            <Link href={rec.learn} target="_blank" rel="noopener noreferrer">
              Learn more
            </Link>
          )}
          <Button component={RouterLink} to={`${base}/resources/detail?resourceId=${encodeURIComponent(rec.resourceId)}`} variant="outlined" onClick={onClose}>
            Open resource
          </Button>
        </Stack>
      )}
    </Drawer>
  )
}
