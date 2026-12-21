import { useMemo, useState } from 'react'
import { useParams, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import {
  Alert,
  AlertTitle,
  Box,
  Button,
  Chip,
  Link,
  MenuItem,
  Paper,
  Stack,
  Tab,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TablePagination,
  TableRow,
  TableSortLabel,
  Tabs,
  TextField,
  Typography,
} from '@mui/material'
import CopyIcon from '@mui/icons-material/ContentCopy'
import DownloadIcon from '@mui/icons-material/FileDownloadOutlined'
import WarningIcon from '@mui/icons-material/WarningAmberOutlined'
import { api, type PluginRun } from '../api/client'
import { ErrorState, Loading } from '../components/common'
import { distinctValues, filterRows, isHttpUrl, readableHeader, sortRows, statusTone, toCsv, type Sort } from '../pluginTable'
import { usePageTitle } from '../usePageTitle'

export function PluginsView() {
  usePageTitle('Plugins')
  const { id = '' } = useParams()
  const [params, setParams] = useSearchParams()
  const runs = useQuery({ queryKey: ['session-plugins', id], queryFn: () => api.sessionPlugins(id) })

  if (runs.isLoading) return <Loading label="Loading plugin results" />
  if (runs.error) return <ErrorState error={runs.error} />
  const items = runs.data?.items ?? []
  if (items.length === 0) return <Alert severity="info">No plugin ran in this session.</Alert>

  const run = items.find((r) => r.name === params.get('plugin')) ?? items[0]
  const sheet = run.sheets.find((s) => s.name === params.get('sheet')) ?? run.sheets[0]
  const select = (plugin: string, sheetName?: string) => setParams(sheetName ? { plugin, sheet: sheetName } : { plugin }, { replace: true })

  return (
    <Stack spacing={2}>
      <Box component="nav" aria-label="Plugins" sx={{ borderBottom: 1, borderColor: 'divider' }}>
        <Tabs value={run.name} variant="scrollable" scrollButtons="auto">
          {items.map((r) => (
            <Tab
              key={r.name}
              value={r.name}
              onClick={() => select(r.name)}
              label={
                <Stack direction="row" spacing={0.75} sx={{ alignItems: 'center' }}>
                  <span>{r.name}</span>
                  {r.partial && <WarningIcon fontSize="small" color="warning" titleAccess="Partial results" />}
                </Stack>
              }
            />
          ))}
        </Tabs>
      </Box>

      <PluginHeader run={run} />

      {run.sheets.length > 1 && (
        <Tabs value={sheet.name} variant="scrollable" aria-label="Result sheets">
          {run.sheets.map((s) => (
            <Tab key={s.name} value={s.name} label={`${s.name} (${s.rows})`} onClick={() => select(run.name, s.name)} />
          ))}
        </Tabs>
      )}

      {sheet ? <SheetTable key={`${run.name}/${sheet.name}`} id={id} plugin={run.name} sheet={sheet.name} /> : <Alert severity="info">This plugin produced no result rows.</Alert>}
    </Stack>
  )
}

function PluginHeader({ run }: { run: PluginRun }) {
  return (
    <Stack spacing={1}>
      {run.description && <Typography color="text.secondary">{run.description}</Typography>}
      {run.partial && (
        <Alert severity="warning" icon={<WarningIcon />}>
          <AlertTitle>Partial results</AlertTitle>
          The results below are usable but incomplete.
          {run.partialReasons.length > 0 && (
            <Box component="ul" sx={{ m: 0, mt: 0.5, pl: 3 }}>
              {run.partialReasons.map((r) => (
                <li key={r}>{r}</li>
              ))}
            </Box>
          )}
        </Alert>
      )}
    </Stack>
  )
}

const pageSizes = [25, 50, 100]

function SheetTable({ id, plugin, sheet }: { id: string; plugin: string; sheet: string }) {
  const table = useQuery({ queryKey: ['plugin-table', id, plugin, sheet], queryFn: () => api.pluginTable(id, plugin, sheet) })
  const [search, setSearch] = useState('')
  const [colFilters, setColFilters] = useState<Record<number, string>>({})
  const [sort, setSort] = useState<Sort | undefined>()
  const [page, setPage] = useState(0)
  const [pageSize, setPageSize] = useState(pageSizes[1])
  const [copied, setCopied] = useState(false)

  const rows = table.data?.rows
  const columns = table.data?.columns
  const dropdowns = useMemo(() => {
    const out = new Map<number, string[]>()
    columns?.forEach((_, i) => {
      const v = rows && distinctValues(rows, i)
      if (v && v.length > 1) out.set(i, v)
    })
    return out
  }, [rows, columns])
  const visible = useMemo(
    () => sortRows(filterRows(rows ?? [], search, colFilters, new Set(dropdowns.keys())), sort),
    [rows, search, colFilters, dropdowns, sort],
  )

  if (table.isLoading) return <Loading label="Loading results" />
  if (table.error) return <ErrorState error={table.error} />
  if (!rows || !columns) return null
  if (rows.length === 0) return <Alert severity="info">No rows in this sheet.</Alert>

  const filtering = search !== '' || Object.values(colFilters).some((v) => v !== '')
  const clear = () => {
    setSearch('')
    setColFilters({})
    setPage(0)
  }
  const shown = visible.slice(page * pageSize, (page + 1) * pageSize)
  const copy = async () => {
    await navigator.clipboard.writeText([columns, ...visible].map((r) => r.join('\t')).join('\n'))
    setCopied(true)
    setTimeout(() => setCopied(false), 2000)
  }
  const download = () => {
    const url = URL.createObjectURL(new Blob([toCsv(columns, visible)], { type: 'text/csv;charset=utf-8' }))
    const a = document.createElement('a')
    a.href = url
    a.download = `${plugin}-${sheet}.csv`.replace(/[^\w.-]+/g, '_')
    a.click()
    URL.revokeObjectURL(url)
  }

  return (
    <Paper variant="outlined">
      <Stack direction="row" spacing={1.5} sx={{ p: 1.5, alignItems: 'center', flexWrap: 'wrap', rowGap: 1 }}>
        <TextField size="small" label="Search all columns" value={search} onChange={(e) => { setSearch(e.target.value); setPage(0) }} sx={{ minWidth: 260 }} />
        <Button size="small" onClick={clear} disabled={!filtering}>
          Clear filters
        </Button>
        <Typography variant="body2" color="text.secondary" role="status" sx={{ flexGrow: 1 }}>
          {filtering ? `${visible.length} of ${rows.length} rows` : `${rows.length} rows`}
        </Typography>
        <Button size="small" startIcon={<CopyIcon />} onClick={() => void copy()}>
          {copied ? 'Copied' : 'Copy'}
        </Button>
        <Button size="small" startIcon={<DownloadIcon />} onClick={download}>
          CSV
        </Button>
      </Stack>
      <TableContainer sx={{ maxHeight: '65vh' }}>
        <Table size="small" stickyHeader aria-label={`${plugin} ${sheet} results`}>
          <TableHead>
            <TableRow>
              {columns.map((c, i) => (
                <TableCell key={c} aria-sort={sort?.col === i ? (sort.desc ? 'descending' : 'ascending') : undefined} sx={{ verticalAlign: 'top' }}>
                  <TableSortLabel
                    active={sort?.col === i}
                    direction={sort?.col === i && sort.desc ? 'desc' : 'asc'}
                    onClick={() => setSort(sort?.col === i ? (sort.desc ? undefined : { col: i, desc: true }) : { col: i, desc: false })}
                  >
                    {readableHeader(c)}
                  </TableSortLabel>
                  <ColumnFilter label={readableHeader(c)} options={dropdowns.get(i)} value={colFilters[i] ?? ''} onChange={(v) => { setColFilters({ ...colFilters, [i]: v }); setPage(0) }} />
                </TableCell>
              ))}
            </TableRow>
          </TableHead>
          <TableBody>
            {shown.map((r, ri) => (
              <TableRow key={page * pageSize + ri} hover>
                {r.map((cell, ci) => (
                  <TableCell key={ci} sx={{ wordBreak: 'break-word', minWidth: 90 }}>
                    <Cell value={cell} />
                  </TableCell>
                ))}
              </TableRow>
            ))}
            {visible.length === 0 && (
              <TableRow>
                <TableCell colSpan={columns.length}>
                  <Typography color="text.secondary" sx={{ py: 2, textAlign: 'center' }}>
                    No rows match the filters.
                  </Typography>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </TableContainer>
      <TablePagination
        component="div"
        count={visible.length}
        page={page}
        rowsPerPage={pageSize}
        rowsPerPageOptions={pageSizes}
        onPageChange={(_, p) => setPage(p)}
        onRowsPerPageChange={(e) => { setPageSize(Number(e.target.value)); setPage(0) }}
      />
    </Paper>
  )
}

function ColumnFilter({ label, options, value, onChange }: { label: string; options?: string[]; value: string; onChange: (v: string) => void }) {
  return (
    <TextField
      select={!!options}
      size="small"
      variant="standard"
      fullWidth
      placeholder="Filter"
      value={value}
      onChange={(e) => onChange(e.target.value)}
      inputProps={{ 'aria-label': `Filter ${label}` }}
      SelectProps={options ? { displayEmpty: true } : undefined}
      sx={{ mt: 0.5 }}
    >
      {options && [
        <MenuItem key="" value="">
          <em>All</em>
        </MenuItem>,
        ...options.map((o) => (
          <MenuItem key={o} value={o}>
            {o === '' ? '(empty)' : o}
          </MenuItem>
        )),
      ]}
    </TextField>
  )
}

function Cell({ value }: { value: string }) {
  if (isHttpUrl(value)) {
    return (
      <Link href={value} target="_blank" rel="noopener noreferrer">
        {value}
      </Link>
    )
  }
  const tone = statusTone(value)
  if (tone) return <Chip size="small" variant="outlined" color={tone} label={value} />
  return <>{value}</>
}
