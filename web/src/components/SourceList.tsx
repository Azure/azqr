import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import { Stack } from '@mui/material'
import type { Page, SourceFilters } from '../api/client'
import type { Option } from '../filterOptions'
import { useDebounced } from '../useDebounced'
import { tableDefaults, tableFromUrl, tableToUrl, useUrlState } from '../useUrlState'
import { DataTable, pagingParams } from './DataTable'
import { FilterSelect, SearchBox } from './Filters'
import { ErrorState, Loading } from './common'

export interface FilterSpec {
  param: keyof SourceFilters
  label: string
  options: Option[] | undefined
}

interface Props<T> {
  sessionId: string
  resource: string
  label: string
  columns: ColumnDef<T>[]
  fetch: (id: string, f: SourceFilters) => Promise<Page<T>>
  filters: FilterSpec[]
  searchLabel?: string
  // urlPrefix namespaces this list's URL params when several lists share one route.
  urlPrefix?: string
}

// useSourceFilters reads a source list's filters and search from the URL, so other parts of the
// page (such as a summary) can follow the same state as the list.
export function useSourceFilters(params: (keyof SourceFilters)[], urlPrefix = '') {
  const defaults: Record<string, string | number> = { search: '', ...tableDefaults }
  for (const p of params) defaults[p] = ''
  return useUrlState(defaults, urlPrefix)
}

// One server-paged, filterable and sortable table for a stored result source.
export function SourceList<T>({ sessionId, resource, label, columns, fetch, filters, searchLabel, urlPrefix = '' }: Props<T>) {
  const [ui, setUi] = useSourceFilters(
    filters.map((s) => s.param),
    urlPrefix,
  )
  const table = tableFromUrl(ui as { page: number; size: number; sort: string })
  const search = String(ui.search)
  const debounced = useDebounced(search)

  const values: Record<string, string> = {}
  for (const s of filters) values[s.param] = String(ui[s.param] ?? '')
  const f: SourceFilters = { ...values, search: debounced }
  const list = useQuery({
    queryKey: [resource, sessionId, f, table],
    queryFn: () => fetch(sessionId, { ...f, ...pagingParams(table) }),
    placeholderData: keepPreviousData,
  })

  return (
    <>
      <Stack direction="row" spacing={1.5} useFlexGap sx={{ mb: 2, flexWrap: 'wrap' }}>
        <SearchBox label={searchLabel} value={search} onChange={(v) => setUi({ search: v, page: 0 }, { replace: true })} />
        {filters.map((s) => (
          <FilterSelect key={s.param} label={s.label} value={values[s.param]} options={s.options} onChange={(v) => setUi({ [s.param]: v, page: 0 })} />
        ))}
      </Stack>
      {list.error ? (
        <ErrorState error={list.error} />
      ) : !list.data ? (
        <Loading />
      ) : (
        <DataTable
          label={label}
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
