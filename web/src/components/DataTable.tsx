import { useState, type KeyboardEvent, type MouseEvent } from 'react'
import { flexRender, getCoreRowModel, useReactTable, type ColumnDef, type SortingState } from '@tanstack/react-table'
import { visuallyHidden } from '@mui/utils'
import { Box, Paper, Table, TableBody, TableCell, TableContainer, TableHead, TablePagination, TableRow, TableSortLabel, Typography } from '@mui/material'

export interface ServerTableState {
  page: number
  pageSize: number
  sorting: SortingState
}

interface Props<T> {
  columns: ColumnDef<T>[]
  rows: T[]
  total: number
  state: ServerTableState
  onChange: (next: ServerTableState) => void
  label: string
  onRowClick?: (row: T) => void
  // Accessible name for a clickable row, e.g. the text of its first cell.
  rowLabel?: (row: T) => string
  loading?: boolean
}

// Paging and sorting are server-side: column ids must be the API sort keys.
export function DataTable<T>({ columns, rows, total, state, onChange, label, onRowClick, rowLabel, loading }: Props<T>) {
  const table = useReactTable({
    data: rows,
    columns,
    getCoreRowModel: getCoreRowModel(),
    manualPagination: true,
    manualSorting: true,
    rowCount: total,
    state: { sorting: state.sorting, pagination: { pageIndex: state.page, pageSize: state.pageSize } },
  })

  // The count is announced politely once loading settles, not on every intermediate render.
  const countText = `${total} ${total === 1 ? 'result' : 'results'}`
  const [announced, setAnnounced] = useState(loading ? '' : countText)
  if (!loading && announced !== countText) setAnnounced(countText)

  // Links and buttons inside a clickable row keep their own action and do not also open the row.
  const rowClick = (e: MouseEvent<HTMLTableRowElement>, row: T) => {
    const interactive = (e.target as Element).closest('a, button, input, select, textarea, [role="button"]')
    if (interactive && interactive !== e.currentTarget && e.currentTarget.contains(interactive)) return
    onRowClick?.(row)
  }

  const rowKeyDown = (e: KeyboardEvent<HTMLTableRowElement>, row: T) => {
    if (e.target !== e.currentTarget || (e.key !== 'Enter' && e.key !== ' ')) return
    e.preventDefault()
    onRowClick?.(row)
  }

  const sort = state.sorting[0]
  const toggle = (id: string) => {
    const next: SortingState = sort?.id === id ? (sort.desc ? [] : [{ id, desc: true }]) : [{ id, desc: false }]
    onChange({ ...state, page: 0, sorting: next })
  }

  return (
    <Paper variant="outlined" aria-busy={loading}>
      <Box role="status" aria-live="polite" sx={visuallyHidden}>
        {announced}
      </Box>
      <TableContainer>
        <Table size="small" aria-label={label}>
          <TableHead>
            {table.getHeaderGroups().map((hg) => (
              <TableRow key={hg.id}>
                {hg.headers.map((h) => {
                  const sortable = h.column.columnDef.enableSorting !== false
                  const active = sort?.id === h.column.id
                  const direction = active && sort.desc ? 'desc' : 'asc'
                  return (
                    <TableCell key={h.id} aria-sort={active ? (direction === 'desc' ? 'descending' : 'ascending') : undefined}>
                      {sortable ? (
                        <TableSortLabel active={active} direction={direction} onClick={() => toggle(h.column.id)}>
                          {flexRender(h.column.columnDef.header, h.getContext())}
                        </TableSortLabel>
                      ) : (
                        flexRender(h.column.columnDef.header, h.getContext())
                      )}
                    </TableCell>
                  )
                })}
              </TableRow>
            ))}
          </TableHead>
          <TableBody>
            {table.getRowModel().rows.map((row) => (
              <TableRow
                key={row.id}
                hover={!!onRowClick}
                onClick={onRowClick ? (e) => rowClick(e, row.original) : undefined}
                onKeyDown={onRowClick ? (e) => rowKeyDown(e, row.original) : undefined}
                tabIndex={onRowClick ? 0 : undefined}
                aria-label={onRowClick && rowLabel ? rowLabel(row.original) : undefined}
                sx={
                  onRowClick
                    ? { cursor: 'pointer', '&:focus-visible': { outline: '2px solid', outlineColor: 'primary.main', outlineOffset: -2 } }
                    : undefined
                }
              >
                {row.getVisibleCells().map((cell) => (
                  <TableCell key={cell.id}>{flexRender(cell.column.columnDef.cell, cell.getContext())}</TableCell>
                ))}
              </TableRow>
            ))}
            {rows.length === 0 && (
              <TableRow>
                <TableCell colSpan={columns.length}>
                  <Typography color="text.secondary" sx={{ py: 2, textAlign: 'center' }}>
                    {loading ? 'Loading…' : 'Nothing to show.'}
                  </Typography>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </TableContainer>
      <TablePagination
        component="div"
        count={total}
        page={state.page}
        rowsPerPage={state.pageSize}
        rowsPerPageOptions={[25, 50, 100, 200]}
        onPageChange={(_, page) => onChange({ ...state, page })}
        onRowsPerPageChange={(e) => onChange({ ...state, page: 0, pageSize: Number(e.target.value) })}
        slotProps={{ actions: { previousButton: { 'aria-label': `Previous page of ${label}` }, nextButton: { 'aria-label': `Next page of ${label}` } } }}
      />
    </Paper>
  )
}

export const initialTableState: ServerTableState = { page: 0, pageSize: 50, sorting: [] }

export function pagingParams(s: ServerTableState) {
  const sort = s.sorting[0]
  return { limit: s.pageSize, offset: s.page * s.pageSize, sortBy: sort?.id, sortDesc: sort?.desc }
}
