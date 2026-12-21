import { useMemo, useRef } from 'react'
import { Link as RouterLink } from 'react-router-dom'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import { Link, Stack, ToggleButton, ToggleButtonGroup } from '@mui/material'
import { api, type Resource } from '../api/client'
import { DataTable, pagingParams } from '../components/DataTable'
import { FilterSelect, SearchBox } from '../components/Filters'
import { FilterChips, type ActiveFilter } from '../components/FilterChips'
import { ErrorState, Loading } from '../components/common'
import { useDebounced } from '../useDebounced'
import { multiFilterChips, subscriptionOptions, withCounts, type Option } from '../filterOptions'
import { useSessionId } from './SessionLayout'
import { usePageTitle } from '../usePageTitle'
import { tableDefaults, tableFromUrl, tableToUrl, useUrlState } from '../useUrlState'

const none: string[] = []
const defaults = { type: none, subscriptionId: none, resourceGroup: none, location: none, search: '', scope: '', ...tableDefaults }

type MultiKey = 'type' | 'subscriptionId' | 'resourceGroup' | 'location'
const multiFilters: { key: MultiKey; label: string }[] = [
  { key: 'type', label: 'Type' },
  { key: 'subscriptionId', label: 'Subscription' },
  { key: 'resourceGroup', label: 'Resource group' },
  { key: 'location', label: 'Location' },
]
const cleared = { type: none, subscriptionId: none, resourceGroup: none, location: none, search: '', page: 0 }

export function ResourcesView() {
  usePageTitle('Resources')
  const id = useSessionId()
  const [ui, setUi] = useUrlState(defaults)
  const { search, type, subscriptionId, resourceGroup, location } = ui
  const outOfScope = ui.scope === 'out'
  const table = tableFromUrl(ui)
  const debounced = useDebounced(search)

  const filters = useQuery({ queryKey: ['filters', id], queryFn: () => api.filters(id) })
  const f = { type, subscriptionId, resourceGroup, location, search: debounced, outOfScope }
  const list = useQuery({
    queryKey: ['resources', id, f, table],
    queryFn: () => api.resources(id, { ...f, ...pagingParams(table) }),
    placeholderData: keepPreviousData,
  })
  const filter = (key: MultiKey) => (v: string[]) => setUi({ [key]: v, page: 0 })
  const searchRef = useRef<HTMLInputElement>(null)

  const facets = filters.data?.facets?.resources
  const options: Record<MultiKey, Option[] | undefined> = {
    type: withCounts(filters.data?.resourceTypes, facets?.type),
    subscriptionId: withCounts(subscriptionOptions(filters.data?.subscriptions), facets?.subscriptionId),
    resourceGroup: withCounts(filters.data?.resourceGroups, facets?.resourceGroup),
    location: withCounts(filters.data?.locations, facets?.location),
  }
  const active: ActiveFilter[] = [
    ...(search ? [{ key: 'search', label: 'Search', value: search }] : []),
    ...multiFilterChips(multiFilters, ui, options),
  ]
  const remove = (a: ActiveFilter) =>
    setUi(a.key === 'search' ? { search: '', page: 0 } : { [a.key]: ui[a.key as MultiKey].filter((v) => v !== a.value), page: 0 })
  const base = `/sessions/${encodeURIComponent(id)}`

  const columns = useMemo<ColumnDef<Resource>[]>(
    () => [
      {
        id: 'name',
        header: 'Name',
        cell: ({ row }) =>
          outOfScope ? (
            <span title={row.original.id}>{row.original.name}</span>
          ) : (
            <Link component={RouterLink} to={`${base}/resources/detail?resourceId=${encodeURIComponent(row.original.id)}`} title={row.original.id}>
              {row.original.name}
            </Link>
          ),
      },
      { id: 'type', header: 'Type', cell: ({ row }) => row.original.type },
      { id: 'resource_group', header: 'Resource group', cell: ({ row }) => row.original.resourceGroup },
      { id: 'location', header: 'Location', cell: ({ row }) => row.original.location },
      { id: 'subscription_id', header: 'Subscription', cell: ({ row }) => row.original.subscriptionId },
      { id: 'sku', header: 'SKU', enableSorting: false, cell: ({ row }) => [row.original.skuTier, row.original.skuName].filter(Boolean).join(' ') || '–' },
    ],
    [base, outOfScope],
  )

  return (
    <>
      <Stack direction="row" spacing={1.5} useFlexGap sx={{ mb: 2, flexWrap: 'wrap' }}>
        <ToggleButtonGroup
          exclusive
          size="small"
          aria-label="Resource scope"
          value={outOfScope ? 'out' : 'in'}
          onChange={(_, v: string | null) => v && setUi({ scope: v === 'out' ? 'out' : '', ...cleared })}
        >
          <ToggleButton value="in">In scope</ToggleButton>
          <ToggleButton value="out">Out of scope</ToggleButton>
        </ToggleButtonGroup>
        <SearchBox value={search} inputRef={searchRef} onChange={(v) => setUi({ search: v, page: 0 }, { replace: true })} />
        {!outOfScope &&
          multiFilters.map(({ key, label }) => <FilterSelect key={key} multiple label={label} value={ui[key]} options={options[key]} onChange={filter(key)} />)}
      </Stack>
      <FilterChips filters={active} onRemove={remove} onClearAll={() => setUi(cleared)} fallbackFocus={searchRef} />
      {list.error ? (
        <ErrorState error={list.error} />
      ) : !list.data ? (
        <Loading />
      ) : (
        <DataTable
          label="Resources"
          columns={columns}
          rows={list.data.items}
          total={list.data.total}
          state={table}
          onChange={(t) => setUi(tableToUrl(t))}
          loading={list.isFetching}
        />
      )}
    </>
  )
}
