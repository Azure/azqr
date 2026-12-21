import { keepPreviousData, useQuery } from '@tanstack/react-query'
import {
  Box,
  Chip,
  FormControl,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TablePagination,
  TableRow,
  ToggleButton,
  ToggleButtonGroup,
  Typography,
} from '@mui/material'
import { api, type FindingChange } from '../api/client'
import { SearchBox } from '../components/Filters'
import { ErrorState, ImpactChip, Loading, PageHeader } from '../components/common'
import { ResourceCell } from '../components/ResourceCell'
import { formatDate } from '../format'
import { useDebounced } from '../useDebounced'
import { usePageTitle } from '../usePageTitle'
import { useUrlState } from '../useUrlState'

type Section = 'recommendations' | 'resources' | 'findings'

const findingChangeLabel: Record<FindingChange['change'], string> = { new: 'New', resolved: 'Resolved', unchanged: 'Unchanged' }

function SessionSelect({ label, value, onChange }: { label: string; value: string; onChange: (v: string) => void }) {
  const sessions = useQuery({ queryKey: ['sessions', 'compare-picker'], queryFn: () => api.sessions({ limit: 200 }) })
  const items = sessions.data?.items ?? []
  // aria-labelledby is a space-separated ID list, so the label must not leak spaces into the ID.
  const id = `compare-${label.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`
  return (
    <FormControl size="small" sx={{ minWidth: 300 }}>
      <InputLabel id={`${id}-label`}>{label}</InputLabel>
      <Select labelId={`${id}-label`} label={label} value={value} onChange={(e) => onChange(e.target.value)}>
        {value && !items.some((s) => s.id === value) && <MenuItem value={value}>{value}</MenuItem>}
        {items.map((s) => (
          <MenuItem key={s.id} value={s.id}>
            {formatDate(s.startedAt)} · {s.status} · {s.id.slice(0, 8)}
          </MenuItem>
        ))}
      </Select>
    </FormControl>
  )
}

function Stat({ label, value }: { label: string; value?: number }) {
  return (
    <Paper variant="outlined" sx={{ p: 1.5, minWidth: 150 }}>
      <Typography variant="body2" color="text.secondary">
        {label}
      </Typography>
      <Typography variant="h2" component="p">
        {value ?? 0}
      </Typography>
    </Paper>
  )
}

function Diff({ n }: { n?: number }) {
  if (!n) return <>0</>
  return <>{n > 0 ? `+${n}` : n}</>
}

export function CompareView() {
  usePageTitle('Compare sessions')
  // Findings state uses the "f." keys in the same hook so one update can reset both tables.
  const [ui, setUi] = useUrlState({
    source: '',
    target: '',
    section: 'recommendations',
    change: '',
    search: '',
    page: 0,
    size: 50,
    'f.change': '',
    'f.search': '',
    'f.impact': '',
    'f.page': 0,
  })
  const { source, target } = ui
  const section: Section = ui.section === 'resources' || ui.section === 'findings' ? ui.section : 'recommendations'
  const findings = section === 'findings'
  const changeType = ui.change
  const { search, page, size: pageSize } = ui
  const debounced = useDebounced(search)
  const fChange = ui['f.change']
  const fImpact = ui['f.impact']
  const fSearch = ui['f.search']
  const fPage = ui['f.page']
  const fDebounced = useDebounced(fSearch)

  const setPair = (next: { source?: string; target?: string }) => setUi({ ...next, page: 0, 'f.page': 0 })

  // In the findings section the session diff only supplies the summary cards.
  const cmpSection = findings ? 'recommendations' : section
  const cmpChange = findings ? '' : changeType
  const cmpSearch = findings ? '' : debounced
  const cmpLimit = findings ? 1 : pageSize
  const cmpOffset = findings ? 0 : page * pageSize
  const cmp = useQuery({
    queryKey: ['compare', source, target, cmpSection, cmpChange, cmpSearch, cmpLimit, cmpOffset],
    queryFn: () => api.compare({ source, target, section: cmpSection, changeType: cmpChange, search: cmpSearch, limit: cmpLimit, offset: cmpOffset }),
    enabled: !!source && !!target,
    placeholderData: keepPreviousData,
  })

  const fnd = useQuery({
    queryKey: ['compare-findings', source, target, fChange, fImpact, fDebounced, fPage, pageSize],
    queryFn: () =>
      api.compareFindings({
        source,
        target,
        change: fChange as '' | FindingChange['change'],
        impact: fImpact,
        search: fDebounced,
        limit: pageSize,
        offset: fPage * pageSize,
      }),
    enabled: findings && !!source && !!target,
    placeholderData: keepPreviousData,
  })

  const sum = cmp.data?.summary
  const total = section === 'resources' ? cmp.data?.resourceTotal : cmp.data?.recommendationTotal
  const error = cmp.error ?? (findings ? fnd.error : null)

  return (
    <>
      <PageHeader title="Compare sessions" />
      <Stack direction="row" spacing={2} useFlexGap sx={{ mb: 2, flexWrap: 'wrap' }}>
        <SessionSelect label="Source (older)" value={source} onChange={(v) => setPair({ source: v })} />
        <SessionSelect label="Target (newer)" value={target} onChange={(v) => setPair({ target: v })} />
      </Stack>
      {!source || !target ? (
        <Typography color="text.secondary">Pick two sessions to see what changed between them.</Typography>
      ) : error ? (
        <ErrorState error={error} />
      ) : !cmp.data ? (
        <Loading />
      ) : (
        <Stack spacing={2}>
          <Stack direction="row" spacing={2} useFlexGap sx={{ flexWrap: 'wrap' }}>
            <Stat label="Resources added" value={sum?.resourcesAdded} />
            <Stat label="Resources removed" value={sum?.resourcesRemoved} />
            <Stat label="Recommendations added" value={sum?.recommendationsAdded} />
            <Stat label="Recommendations removed" value={sum?.recommendationsRemoved} />
            <Stat label="Recommendations changed" value={sum?.recommendationsChanged} />
          </Stack>
          <Stack direction="row" spacing={1.5} useFlexGap sx={{ flexWrap: 'wrap', alignItems: 'center' }}>
            <ToggleButtonGroup
              exclusive
              size="small"
              value={section}
              aria-label="Section"
              onChange={(_, v: Section | null) => {
                if (v) setUi({ section: v, change: v === 'resources' && changeType === 'changed' ? '' : changeType, page: 0 })
              }}
            >
              <ToggleButton value="recommendations">Recommendations</ToggleButton>
              <ToggleButton value="resources">Resources</ToggleButton>
              <ToggleButton value="findings">Findings</ToggleButton>
            </ToggleButtonGroup>
            {findings ? (
              <>
                <FormControl size="small" sx={{ minWidth: 150 }}>
                  <InputLabel id="finding-change-label">Finding change</InputLabel>
                  <Select
                    labelId="finding-change-label"
                    label="Finding change"
                    value={fChange}
                    onChange={(e) => setUi({ 'f.change': e.target.value, 'f.page': 0 })}
                  >
                    <MenuItem value="">All</MenuItem>
                    <MenuItem value="new">New</MenuItem>
                    <MenuItem value="resolved">Resolved</MenuItem>
                    <MenuItem value="unchanged">Unchanged</MenuItem>
                  </Select>
                </FormControl>
                <FormControl size="small" sx={{ minWidth: 150 }}>
                  <InputLabel id="finding-impact-label">Impact</InputLabel>
                  <Select
                    labelId="finding-impact-label"
                    label="Impact"
                    value={fImpact}
                    onChange={(e) => setUi({ 'f.impact': e.target.value, 'f.page': 0 })}
                  >
                    <MenuItem value="">All</MenuItem>
                    <MenuItem value="High">High</MenuItem>
                    <MenuItem value="Medium">Medium</MenuItem>
                    <MenuItem value="Low">Low</MenuItem>
                  </Select>
                </FormControl>
                <SearchBox value={fSearch} onChange={(v) => setUi({ 'f.search': v, 'f.page': 0 }, { replace: true })} />
              </>
            ) : (
              <>
                <FormControl size="small" sx={{ minWidth: 150 }}>
                  <InputLabel id="change-type-label">Change</InputLabel>
                  <Select
                    labelId="change-type-label"
                    label="Change"
                    value={changeType}
                    onChange={(e) => setUi({ change: e.target.value, page: 0 })}
                  >
                    <MenuItem value="">All</MenuItem>
                    <MenuItem value="added">Added</MenuItem>
                    <MenuItem value="removed">Removed</MenuItem>
                    {section === 'recommendations' && <MenuItem value="changed">Changed</MenuItem>}
                  </Select>
                </FormControl>
                <SearchBox
                  value={search}
                  onChange={(v) => setUi({ search: v, page: 0 }, { replace: true })}
                />
              </>
            )}
          </Stack>
          {findings ? (
            <FindingsTable
              source={source}
              target={target}
              data={fnd.data}
              page={fPage}
              pageSize={pageSize}
              onPage={(p) => setUi({ 'f.page': p })}
              onPageSize={(n) => setUi({ size: n, page: 0, 'f.page': 0 })}
            />
          ) : (
            <Paper variant="outlined">
              <TableContainer>
                {section === 'recommendations' ? (
                  <Table size="small" aria-label="Recommendation changes">
                    <TableHead>
                      <TableRow>
                        <TableCell>Change</TableCell>
                        <TableCell>Impact</TableCell>
                        <TableCell>Recommendation</TableCell>
                        <TableCell>Category</TableCell>
                        <TableCell>Resource type</TableCell>
                        <TableCell align="right">Impacted before</TableCell>
                        <TableCell align="right">Impacted after</TableCell>
                        <TableCell align="right">Difference</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {(cmp.data.recommendationChanges ?? []).map((c) => (
                        <TableRow key={`${c.recommendationId}-${c.resourceType}-${c.changeType}`}>
                          <TableCell>
                            <Chip size="small" variant="outlined" label={c.changeType} />
                          </TableCell>
                          <TableCell>{c.impact && <ImpactChip impact={c.impact} />}</TableCell>
                          <TableCell>{c.recommendation}</TableCell>
                          <TableCell>{c.category}</TableCell>
                          <TableCell>{c.resourceType}</TableCell>
                          <TableCell align="right">{c.oldImpactedResources ?? 0}</TableCell>
                          <TableCell align="right">{c.newImpactedResources ?? 0}</TableCell>
                          <TableCell align="right">
                            <Diff n={c.impactedResourcesDiff} />
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                ) : (
                  <Table size="small" aria-label="Resource changes">
                    <TableHead>
                      <TableRow>
                        <TableCell>Change</TableCell>
                        <TableCell>Name</TableCell>
                        <TableCell>Type</TableCell>
                        <TableCell>Resource group</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {(cmp.data.resourceChanges ?? []).map((c) => (
                        <TableRow key={`${c.resourceId}-${c.changeType}`}>
                          <TableCell>
                            <Chip size="small" variant="outlined" label={c.changeType} />
                          </TableCell>
                          <TableCell title={c.resourceId}>{c.name}</TableCell>
                          <TableCell>{c.type}</TableCell>
                          <TableCell>{c.resourceGroup}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                )}
                {total === 0 && (
                  <Box sx={{ p: 3 }}>
                    <Typography color="text.secondary">No changes match.</Typography>
                  </Box>
                )}
              </TableContainer>
              <TablePagination
                component="div"
                count={total ?? 0}
                page={page}
                rowsPerPage={pageSize}
                rowsPerPageOptions={[25, 50, 100, 200]}
                onPageChange={(_, p) => setUi({ page: p })}
                onRowsPerPageChange={(e) => setUi({ size: Number(e.target.value), page: 0, 'f.page': 0 })}
              />
            </Paper>
          )}
        </Stack>
      )}
    </>
  )
}

interface FindingsTableProps {
  source: string
  target: string
  data?: { summary: { new: number; resolved: number; unchanged: number }; items: FindingChange[]; total: number }
  page: number
  pageSize: number
  onPage: (p: number) => void
  onPageSize: (n: number) => void
}

// FindingsTable lists per-resource findings; resolved rows link to the source session, the rest to the target.
function FindingsTable({ source, target, data, page, pageSize, onPage, onPageSize }: FindingsTableProps) {
  if (!data) return <Loading />
  return (
    <Stack spacing={2}>
      <Stack direction="row" spacing={2} useFlexGap sx={{ flexWrap: 'wrap' }}>
        <Stat label="New findings" value={data.summary.new} />
        <Stat label="Resolved findings" value={data.summary.resolved} />
        <Stat label="Unchanged findings" value={data.summary.unchanged} />
      </Stack>
      <Paper variant="outlined">
        <TableContainer>
          <Table size="small" aria-label="Finding changes">
            <TableHead>
              <TableRow>
                <TableCell>Change</TableCell>
                <TableCell>Impact</TableCell>
                <TableCell>Recommendation</TableCell>
                <TableCell>Category</TableCell>
                <TableCell>Resource</TableCell>
                <TableCell>Resource type</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {data.items.map((f) => (
                <TableRow key={`${f.change}-${f.recommendationId}-${f.resourceId}`}>
                  <TableCell>
                    <Chip size="small" variant="outlined" label={findingChangeLabel[f.change]} />
                  </TableCell>
                  <TableCell>{f.impact && <ImpactChip impact={f.impact} />}</TableCell>
                  <TableCell>{f.recommendation || f.recommendationId}</TableCell>
                  <TableCell>{f.category}</TableCell>
                  <TableCell>
                    <ResourceCell id={f.resourceId} sessionId={f.change === 'resolved' ? source : target} label={f.name} />
                  </TableCell>
                  <TableCell>{f.resourceType}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {data.total === 0 && (
            <Box sx={{ p: 3 }}>
              <Typography color="text.secondary">No findings match.</Typography>
            </Box>
          )}
        </TableContainer>
        <TablePagination
          component="div"
          count={data.total}
          page={page}
          rowsPerPage={pageSize}
          rowsPerPageOptions={[25, 50, 100, 200]}
          onPageChange={(_, p) => onPage(p)}
          onRowsPerPageChange={(e) => onPageSize(Number(e.target.value))}
        />
      </Paper>
    </Stack>
  )
}
