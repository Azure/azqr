import { useMemo, useState } from 'react'
import { Link as RouterLink, useNavigate } from 'react-router-dom'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import { Box, Button, Checkbox, FormControl, InputLabel, Link, MenuItem, Select, Stack, TextField, Typography } from '@mui/material'
import CompareIcon from '@mui/icons-material/CompareArrows'
import { visuallyHidden } from '@mui/utils'
import { api, type SessionListItem } from '../api/client'
import { DataTable, pagingParams } from '../components/DataTable'
import { ErrorState, Loading, PageHeader, StatusChip } from '../components/common'
import { formatDate, sessionName } from '../format'
import { usePageTitle } from '../usePageTitle'
import { tableFromUrl, tableToUrl, useUrlState } from '../useUrlState'

const statuses = ['running', 'completed', 'partial', 'failed', 'cancelled']

export function scopeLabel(s: SessionListItem): string {
  return s.scopeId ?? '–'
}

// dayBound turns a yyyy-mm-dd date input value into the RFC 3339 time of the start or end of
// that local day, or undefined when the value is empty or invalid.
export function dayBound(day: string, end: boolean): string | undefined {
  if (!day) return undefined
  const d = new Date(`${day}T${end ? '23:59:59.999' : '00:00:00'}`)
  return Number.isNaN(d.getTime()) ? undefined : d.toISOString()
}

export function SessionsView() {
  usePageTitle('Sessions')
  const navigate = useNavigate()
  const [ui, setUi] = useUrlState({ status: '', scope: '', from: '', to: '', page: 0, size: 25, sort: '' })
  const { status, scope, from, to } = ui
  const table = tableFromUrl(ui)
  const [selected, setSelected] = useState<string[]>([])

  const sessions = useQuery({
    queryKey: ['sessions', table, status, scope, from, to],
    queryFn: () =>
      api.sessions({ ...pagingParams(table), status, scopeId: scope, since: dayBound(from, false), until: dayBound(to, true) }),
    placeholderData: keepPreviousData,
    refetchInterval: (q) => (q.state.data?.items.some((s) => s.status === 'running') ? 5000 : false),
  })

  const scopes = useQuery({ queryKey: ['sessions', 'scopes'], queryFn: () => api.sessions({ limit: 200 }) })
  const scopeIds = useMemo(() => [...new Set((scopes.data?.items ?? []).map((s) => s.scopeId).filter((x): x is string => !!x))], [scopes.data])

  const toggle = (id: string) => setSelected((cur) => (cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id].slice(-2)))

  const columns = useMemo<ColumnDef<SessionListItem>[]>(
    () => [
      {
        id: 'select',
        enableSorting: false,
        header: () => <Box component="span" sx={visuallyHidden}>Select to compare</Box>,
        cell: ({ row }) => (
          <Checkbox
            size="small"
            checked={selected.includes(row.original.id)}
            onChange={() => toggle(row.original.id)}
            inputProps={{ 'aria-label': `Select session ${row.original.id} to compare` }}
          />
        ),
      },
      {
        id: 'name',
        header: 'Name',
        enableSorting: false,
        cell: ({ row }) => (
          <Link component={RouterLink} to={`/sessions/${encodeURIComponent(row.original.id)}`}>
            {sessionName(row.original)}
          </Link>
        ),
      },
      { id: 'started_at', header: 'Started', cell: ({ row }) => formatDate(row.original.startedAt) },
      { id: 'status', header: 'Status', cell: ({ row }) => <StatusChip status={row.original.status} /> },
      { id: 'kind', header: 'Kind', cell: ({ row }) => row.original.kind },
      { id: 'scope', header: 'Scope', enableSorting: false, cell: ({ row }) => <Box sx={{ overflowWrap: 'anywhere' }}>{scopeLabel(row.original)}</Box> },
      { id: 'resources_count', header: 'Resources', cell: ({ row }) => row.original.counts?.resources ?? '–' },
      { id: 'impacted_resources', header: 'Impacted', cell: ({ row }) => row.original.counts?.impactedResources ?? '–' },
      {
        id: 'levels',
        header: 'H / M / L',
        enableSorting: false,
        cell: ({ row }) => {
          const c = row.original.counts
          return (
            <Box component="span" sx={{ whiteSpace: 'nowrap' }}>
              {c ? `${c.impactedHigh} / ${c.impactedMedium} / ${c.impactedLow}` : '–'}
            </Box>
          )
        },
      },
    ],
    [selected],
  )

  return (
    <>
      <PageHeader title="Sessions">
        <Button
          variant="contained"
          startIcon={<CompareIcon />}
          disabled={selected.length !== 2}
          onClick={() => navigate(`/compare?source=${encodeURIComponent(selected[0])}&target=${encodeURIComponent(selected[1])}`)}
        >
          Compare selected ({selected.length}/2)
        </Button>
      </PageHeader>
      <Stack direction="row" spacing={2} useFlexGap sx={{ mb: 2, flexWrap: 'wrap' }}>
        <FormControl size="small" sx={{ minWidth: 160 }}>
          <InputLabel id="status-label">Status</InputLabel>
          <Select
            labelId="status-label"
            label="Status"
            value={status}
            onChange={(e) => setUi({ status: e.target.value, page: 0 })}
          >
            <MenuItem value="">All</MenuItem>
            {statuses.map((s) => (
              <MenuItem key={s} value={s}>
                {s}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <FormControl size="small" sx={{ minWidth: 220 }}>
          <InputLabel id="scope-label">Scope</InputLabel>
          <Select
            labelId="scope-label"
            label="Scope"
            value={scope}
            onChange={(e) => setUi({ scope: e.target.value, page: 0 })}
          >
            <MenuItem value="">All scopes</MenuItem>
            {scopeIds.map((s) => (
              <MenuItem key={s} value={s}>
                {s.length > 40 ? `${s.slice(0, 40)}…` : s}
              </MenuItem>
            ))}
          </Select>
        </FormControl>
        <TextField
          size="small"
          type="date"
          label="From"
          value={from}
          onChange={(e) => setUi({ from: e.target.value, page: 0 })}
          InputLabelProps={{ shrink: true }}
          inputProps={{ max: to || undefined }}
        />
        <TextField
          size="small"
          type="date"
          label="To"
          value={to}
          onChange={(e) => setUi({ to: e.target.value, page: 0 })}
          InputLabelProps={{ shrink: true }}
          inputProps={{ min: from || undefined }}
        />
      </Stack>

      {sessions.error ? (
        <ErrorState error={sessions.error} />
      ) : !sessions.data ? (
        <Loading />
      ) : (
        <Box>
          {sessions.data.total === 0 ? (
            <Typography color="text.secondary" sx={{ py: 3 }}>
              No sessions yet. Run <code>azqr scan</code> or{' '}
              <Link component={RouterLink} to="/scan">
                start a scan
              </Link>
              .
            </Typography>
          ) : (
            <DataTable
              label="Sessions"
              columns={columns}
              rows={sessions.data.items}
              total={sessions.data.total}
              state={table}
              onChange={(t) => setUi(tableToUrl(t))}
              loading={sessions.isFetching}
              onRowClick={(s) => navigate(`/sessions/${encodeURIComponent(s.id)}`)}
              rowLabel={(s) => `Open session ${sessionName(s)}`}
            />
          )}
        </Box>
      )}
    </>
  )
}
